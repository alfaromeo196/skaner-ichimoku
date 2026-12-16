#!/usr/bin/env python3
"""Cotygodniowe wideo z okazjami D1 – wersja prywatna (tylko Telegram).

Czyta ostatni raport D1 (docs/index.html) i pliki stanu skanera, buduje trzy wideo
z polskim lektorem: średnie (5–8 min) i długie (10–15 min); krótkie wyłączone,
i wysyła je na Telegram (sekrety ICHIMOKU_TELEGRAM_TOKEN / ICHIMOKU_TELEGRAM_CHAT).

Użycie:  python3 wideo/wideo_tygodnia.py [--bez-glosu] [--bez-wysylki] [--klatki]
"""
import asyncio, datetime as dt, json, math, os, re, shutil, subprocess, sys, textwrap
from pathlib import Path

from bs4 import BeautifulSoup
from PIL import Image, ImageDraw, ImageFont

ROOT = Path(__file__).resolve().parent.parent
OUT = ROOT / "wideo_out"
W, H, FPS = 1280, 720, 30
GLOS = os.environ.get("WIDEO_GLOS", "pl-PL-MarekNeural")
TEMPO = os.environ.get("WIDEO_TEMPO", "+14%")
ARG = set(sys.argv[1:])

# ---------- kolory i czcionki ----------
TLO, TLO2, BIALY, SZARY = (14, 24, 40), (24, 38, 60), (240, 244, 248), (150, 165, 185)
ZIEL, CZERW, ZOLTY, NIEB, FIOL = (38, 166, 120), (220, 70, 70), (240, 180, 40), (70, 140, 230), (140, 100, 220)


def czcionka(rozmiar, gruba=False):
    nazwy = ["DejaVuSans-Bold.ttf" if gruba else "DejaVuSans.ttf"]
    for d in ["/usr/share/fonts/truetype/dejavu", "/usr/share/fonts/dejavu", "/usr/share/fonts/TTF"]:
        for n in nazwy:
            p = Path(d) / n
            if p.exists():
                return ImageFont.truetype(str(p), rozmiar)
    return ImageFont.load_default(rozmiar)


F = {k: czcionka(v, g) for k, (v, g) in {
    "tytul": (54, True), "h1": (40, True), "h2": (30, True), "txt": (25, False), "txtb": (25, True),
    "mały": (20, False), "małyb": (20, True), "wielki": (72, True)}.items()}

# ---------- mowa: zamiana skrótów i liczb na tekst dla lektora ----------
WALUTY = {"EUR": "euro", "USD": "dolar", "GBP": "funt", "JPY": "jen", "CHF": "frank",
          "CAD": "dolar kanadyjski", "AUD": "dolar australijski", "NZD": "dolar nowozelandzki"}
WALUTY_KTO = {"EUR": "euro", "USD": "dolara", "GBP": "funta", "JPY": "jena", "CHF": "franka",
              "CAD": "dolara kanadyjskiego", "AUD": "dolara australijskiego", "NZD": "dolara nowozelandzkiego"}
MIESIACE = ["stycznia", "lutego", "marca", "kwietnia", "maja", "czerwca", "lipca", "sierpnia",
            "września", "października", "listopada", "grudnia"]
DNI_TYG = {"pn": "poniedziałek", "wt": "wtorek", "śr": "środa", "cz": "czwartek", "pt": "piątek",
           "sb": "sobota", "nd": "niedziela"}
DNI_TYG_PELNE = ["poniedziałek", "wtorek", "środa", "czwartek", "piątek", "sobota", "niedziela"]
PORZ = ["", "pierwszego", "drugiego", "trzeciego", "czwartego", "piątego", "szóstego", "siódmego", "ósmego",
        "dziewiątego", "dziesiątego", "jedenastego", "dwunastego", "trzynastego", "czternastego",
        "piętnastego", "szesnastego", "siedemnastego", "osiemnastego", "dziewiętnastego", "dwudziestego",
        "dwudziestego pierwszego", "dwudziestego drugiego", "dwudziestego trzeciego", "dwudziestego czwartego",
        "dwudziestego piątego", "dwudziestego szóstego", "dwudziestego siódmego", "dwudziestego ósmego",
        "dwudziestego dziewiątego", "trzydziestego", "trzydziestego pierwszego"]


AKCJE = {"CZEKAJ NA H4": "czekaj na potwierdzenie z wykresu czterogodzinnego", "CZEKAJ NA STREFĘ": "czekaj na strefę wejścia",
         "ZAMKNIJ CZĘŚĆ": "zamknij część", "SPRZEDAJ": "sprzedaj", "KUP": "kup", "OBSERWUJ": "obserwuj",
         "REALIZACJA ZYSKU": "realizacja zysku", "TREND": "trend", "SPRZEDAŻ": "sprzedaż", "NIC": "nic nie rób"}


METALE = {"XAUUSD": "złoto", "XAGUSD": "srebro"}


def para_mowa(p):
    p = p.replace("=X", "")
    if p in METALE:
        return METALE[p]
    return f"{WALUTY.get(p[:3], p[:3])} {WALUTY.get(p[3:], p[3:])}"


def data_mowa(d, m):
    return f"{PORZ[int(d)]} {MIESIACE[int(m) - 1]}"


def liczba_mowa(s):
    try:
        x = float(s)
    except ValueError:
        return s
    if "." not in s:
        return s
    miejsca = min(len(s.split(".")[1]), 2 if abs(x) >= 20 else 4)
    return f"{x:.{miejsca}f}".replace(".", ",")


def mowa(t):
    t = re.sub(r"\s*\((?:[^()]|\([^()]*\))*\|(?:[^()]|\([^()]*\))*\)", "", t)   # (|CD| = |AB| = 15 (kakugi))
    t = re.sub(r"(?i)zysk/ryzyko do TP1", "zysk do ryzyka do pierwszego celu", t)
    t = re.sub(r"(?i)zysk/ryzyko", "zysk do ryzyka", t)
    t = re.sub(r"(\d{4})-(\d{2})-(\d{2})", lambda m: data_mowa(m[3], m[2]), t)
    t = re.sub(r"\b(pn|wt|śr|cz|pt|sb|nd) (\d{1,2})\.(\d{1,2})\b",
               lambda m: f"{DNI_TYG[m[1]]}, {data_mowa(m[2], m[3])}", t)
    for a, b in AKCJE.items():
        t = t.replace(a, b)
    t = re.sub(r"(?<![\w.])([+-])(\d+)/(\d+)", lambda m: ("plus " if m[1] == "+" else "minus ") + f"{m[2]} na {m[3]}", t)
    t = re.sub(r"(?<![\w.])(\d+)/(\d+)", r"\1 na \2", t)
    for a, b in (("m/m", "miesiąc do miesiąca"), ("r/r", "rok do roku"), ("y/y", "rok do roku"), ("k/k", "kwartał do kwartału")):
        t = t.replace(a, b)
    t = re.sub(r"\b(SELL|BUY) LIMIT\b", lambda m: "zlecenie " + ("sprzedaży" if m[1] == "SELL" else "kupna") + " z limitem", t)
    t = re.sub(r"\b(SELL|BUY) STOP\b", lambda m: "zlecenie " + ("sprzedaży" if m[1] == "SELL" else "kupna") + " stop", t)
    t = re.sub(r"\bSELL\b", "sprzedaż", t)
    t = re.sub(r"\bBUY\b", "kupno", t)
    t = re.sub(r"\b([A-Z]{6})(=X)?\b", lambda m: para_mowa(m[1]) if m[1] in METALE or (m[1][:3] in WALUTY and m[1][3:] in WALUTY) else m[0], t)
    zam = [(r"\bSL\b", "stop"), (r"\bTP1\b", "pierwszy cel"), (r"\bTP2\b", "drugi cel"), (r"\bTP3\b", "trzeci cel"),
           (r"\bwykres 4h\b", "wykres czterogodzinny"), (r"potwierdzenie H4", "potwierdzenie z wykresu czterogodzinnego"),
           (r"\bna H4\b", "na wykresie czterogodzinnym"), (r"z H4\b", "z wykresu czterogodzinnego"), (r"\bH4\b", "wykres czterogodzinny"), (r"\b4h\b", "czterogodzinny"),
           (r"\bD1\b", "wykres dzienny"), (r"zysk/ryzyko", "zysk do ryzyka"), (r"\bpips\b", "pipsów"),
           (r"Henka-Bi", "Henka Bi"), (r"\bNT\b", "N T"), (r"\b2V\b", "dwa V"), (r"\b3V\b", "trzy V"),
           (r"\b2E\b", "dwa E"), (r"(\w)/(\w)", r"\1 i \2"), (r"\bpkt\b", "punktów"), (r"\blota\b", "lota"),
           (r"\bszczyt (?=\w+ \w+)", "szczytu z "), (r"\bdołek (?=\w+ \w+)", "dołka z "), (r"\bzysk do ryzyka (\d)", r"zysk do ryzyka \1"),
           (r"[↓↑→▾✔✖⚠🆕✅]", ""), (r"\s·\s", ", "), (r"\s–\s", ", "), (r"—", ""), (r"\(", ", "), (r"\)", ","),
           (r"„|”", ""), (r"\s+,", ","), (r",\s*[,;]", ","), (r",\s*\.", "."), (r";\s*,", ";"), (r"\s{2,}", " ")]
    for a, b in zam:
        t = re.sub(a, b, t)
    t = re.sub(r"(?<![\d,])(\d+\.\d+)", lambda m: liczba_mowa(m[1]), t)
    t = re.sub(r"(?<![\w.,])\+(\d)", r"plus \1", t)
    t = re.sub(r"(?<![\w.,])-(\d)", r"minus \1", t)
    t = re.sub(r"(?i)zlecenie: zlecenie", "Zlecenie:", t)
    return t.strip(" ,")


# ---------- dane ----------
def wczytaj_json(n, domysl=None):
    p = ROOT / n
    try:
        return json.loads(p.read_text(encoding="utf-8"))
    except Exception:
        return domysl


def tekst(el, sep=" "):
    return el.get_text(sep, strip=True) if el else ""


def dane():
    s = BeautifulSoup((ROOT / "docs/index.html").read_text(encoding="utf-8"), "html.parser")
    r = {"naglowek": tekst(s.select_one("h1")), "karty": [], "sila": [], "sila_uwaga": ""}
    m = re.search(r"(\d{4})-(\d{2})-(\d{2})", r["naglowek"])
    r["data_raportu"] = dt.date(int(m[1]), int(m[2]), int(m[3])) if m else dt.date.today()
    tyg = tekst(s.select_one("#sytuacje small")).strip("()")
    r["tydzien"] = tyg
    for c in s.select("details.k42"):
        g = c.select_one(".k42-g")
        k = {"para": tekst(g.select_one(".k42-para")), "akcja": tekst(g.select_one(".ak")),
             "opis": tekst(g.select_one("small")), "kol": []}
        for d in c.select(".k42-3 > div"):
            cz = [tekst(x) for x in d.find_all(recursive=False)]
            k["kol"].append((cz + ["", "", ""])[:3])
        k["zlecenie"] = tekst(c.select_one(".k42-z"))
        k["co"] = tekst(c.select_one(".coteraz")).replace("Co zrobić:", "").strip()
        k["braki"] = [tekst(li.select_one("b")) + ": " + tekst(li.select_one("small")) for li in c.select("ul.lk-b li")]
        k["uniewaznij"] = ""
        for p in c.select(".k42-c > p.mn"):
            if "Unieważnij" in tekst(p):
                k["uniewaznij"] = tekst(p)
                break
        svg = c.select_one(".lk-wyk svg") or c.select_one("svg")
        k["svg"] = str(svg) if svg else None
        r["karty"].append(k)
    sila = s.find(id="sila")
    if sila:
        blok = sila.find_next_sibling()
        for w in blok.select(".sw-r") if blok else []:
            war = re.match(r"([+-]?\d+\.\d)", tekst(w.select_one("span")))
            r["sila"].append((tekst(w.select_one("b")), float(war[1]) if war else 0.0))
        p = blok.find_next_sibling("p") if blok else None
        r["sila_uwaga"] = tekst(p)
    pm = s.select_one(".pocz-widok .pm")
    r["pomysl_tytul"] = tekst(pm.select_one("h3")) if pm else ""
    r["pomysl"] = [tekst(p) for p in pm.select("p")] if pm else []
    r["makro"] = []
    for tr in s.select("table.makro tr")[1:]:
        td = [tekst(x) for x in tr.select("td")]
        if len(td) >= 3:
            r["makro"].append(td[:5])
    r["sytuacje"] = (wczytaj_json("sytuacje_D1.json", {}) or {}).get("sytuacje") or []
    r["dni_zmiany"] = wczytaj_json("dni_zmiany.json", {}) or {}
    r["dzienniki"] = [(n, (wczytaj_json(f"dziennik_sygnalow_{n}.json", {}) or {}).get("pozycje") or []) for n in ("D1", "H4")]
    r["moje"] = (wczytaj_json("moje_pozycje.json", {}) or {}).get("transakcje") or []
    return r


HANDEL = {"KUP", "SPRZEDAJ", "CZEKAJ NA STREFĘ", "CZEKAJ NA H4", "CZEKAJ NA WYBICIE", "CZEKAJ"}


def grupa(k):
    a = k["akcja"].upper()
    if a in HANDEL or a.startswith("KUP") or a.startswith("SPRZEDAJ") or a.startswith("CZEKAJ"):
        return 1
    if "ZAMKNIJ" in a or "OBSERWUJ" in k["opis"].upper():
        return 2
    return 3


def kolor_akcji(a):
    a = a.upper()
    if a.startswith("KUP"):
        return ZIEL
    if a.startswith("SPRZEDAJ"):
        return CZERW
    if a.startswith("CZEKAJ"):
        return ZOLTY
    if "ZAMKNIJ" in a:
        return FIOL
    return SZARY


# ---------- rysowanie ----------
def plotno():
    im = Image.new("RGB", (W, H), TLO)
    d = ImageDraw.Draw(im)
    d.rectangle([0, H - 6, W, H], fill=NIEB)
    return im, d


def zawin(d, xy, t, font, szer, fill=BIALY, odstep=8, maks_linii=99):
    x, y = xy
    znaki = max(10, int(szer / (font.size * 0.55)))
    linie = []
    for akapit in t.split("\n"):
        linie += textwrap.wrap(akapit, znaki) or [""]
    for i, l in enumerate(linie[:maks_linii]):
        if i == maks_linii - 1 and len(linie) > maks_linii:
            l = l.rstrip() + " …"
        d.text((x, y), l, font=font, fill=fill)
        y += font.size + odstep
    return y


def pastylka(d, xy, t, kol, font=F["txtb"]):
    x, y = xy
    w = d.textlength(t, font=font)
    d.rounded_rectangle([x, y, x + w + 28, y + font.size + 18], radius=12, fill=kol)
    d.text((x + 14, y + 8), t, font=font, fill=(255, 255, 255))
    return x + w + 28


def stopka(d, t):
    d.text((40, H - 40), t, font=F["mały"], fill=SZARY)


def slajd_tytul(r, wersja, sciezka):
    im, d = plotno()
    d.text((80, 150), "Okazje D1 na tydzień", font=F["tytul"], fill=BIALY)
    d.text((80, 225), r["tydzien"] or "", font=F["wielki"], fill=ZOLTY)
    d.text((80, 340), f"Wersja {wersja} · tylko do własnego użytku", font=F["h2"], fill=SZARY)
    d.text((80, 400), r["naglowek"], font=F["txt"], fill=SZARY)
    d.text((80, 560), "Metoda Ichimoku (Hosoda, Sasaki, Kei). To narzędzie do nauki, nie porada inwestycyjna.",
           font=F["mały"], fill=SZARY)
    im.save(sciezka)


def slajd_lista(tytul, wiersze, sciezka, kolumny=None, podtytul="", dopisek=""):
    """wiersze: lista list tekstów; kolumny: lista x-ów."""
    im, d = plotno()
    d.text((60, 40), tytul, font=F["h1"], fill=BIALY)
    y = 100
    if podtytul:
        y = zawin(d, (60, 98), podtytul, F["mały"], W - 120, fill=SZARY) + 6
    kolumny = kolumny or [60]
    wys = F["txt"].size + 16
    if len(wiersze) > 14:
        wys = F["mały"].size + 12
    for i, w in enumerate(wiersze):
        if y > H - 70:
            break
        if i % 2 == 0:
            d.rectangle([40, y - 6, W - 40, y + wys - 10], fill=TLO2)
        for j, (x, t) in enumerate(zip(kolumny, w)):
            kol = BIALY
            if isinstance(t, tuple):
                t, kol = t
            f = F["txtb"] if j == 0 else F["txt"]
            if wys < F["txt"].size + 16:
                f = F["małyb"] if j == 0 else F["mały"]
            szer = (kolumny[j + 1] if j + 1 < len(kolumny) else W - 50) - x - 10
            while d.textlength(t, font=f) > szer and len(t) > 4:
                t = t[:-2]
                if not t.endswith("…"):
                    t = t[:-1] + "…"
            d.text((x, y), t, font=f, fill=kol)
        y += wys
    if dopisek and y < H - 160:
        zawin(d, (60, y + 30), dopisek, F["txt"], W - 120, fill=SZARY, odstep=8, maks_linii=(H - y - 100) // 33)
    im.save(sciezka)


def slajd_karta(k, sciezka, nr=None):
    im, d = plotno()
    d.text((60, 36), k["para"], font=F["wielki"], fill=BIALY)
    x = 60 + d.textlength(k["para"], font=F["wielki"]) + 30
    pastylka(d, (x, 58), k["akcja"], kolor_akcji(k["akcja"]))
    d.text((60, 128), k["opis"], font=F["mały"], fill=SZARY)
    if nr:
        d.text((W - 130, 50), nr, font=F["h2"], fill=SZARY)
    szer = (W - 120 - 40) // 3
    for i, (et, b, sm) in enumerate(k["kol"][:3]):
        x0 = 60 + i * (szer + 20)
        d.rounded_rectangle([x0, 175, x0 + szer, 430], radius=14, fill=TLO2)
        d.text((x0 + 18, 190), et, font=F["mały"], fill=SZARY)
        kol = CZERW if "spadek" in b else ZIEL if "wzrost" in b else ZOLTY if i else BIALY
        d.text((x0 + 18, 222), b, font=F["h2"], fill=kol)
        zawin(d, (x0 + 18, 272), sm, F["mały"], szer - 36, fill=BIALY, odstep=5, maks_linii=6)
    y = 455
    if k["zlecenie"]:
        d.rounded_rectangle([60, y, W - 60, y + 74], radius=12, outline=kolor_akcji(k["akcja"]), width=3)
        zawin(d, (80, y + 10), "Zlecenie: " + k["zlecenie"], F["txtb"], W - 160, odstep=4, maks_linii=2)
        y += 92
    if k["co"]:
        zawin(d, (60, y), "Co zrobić: " + k["co"], F["txt"], W - 120, fill=BIALY, odstep=6, maks_linii=4)
    im.save(sciezka)


def slajd_wykres(k, sciezka, svg_png):
    im, d = plotno()
    d.text((40, 18), k["para"], font=F["h1"], fill=BIALY)
    x = 40 + d.textlength(k["para"], font=F["h1"]) + 20
    x = pastylka(d, (x, 22), k["akcja"], kolor_akcji(k["akcja"]), font=F["małyb"])
    d.text((x + 16, 30), k["opis"], font=F["mały"], fill=SZARY)
    if svg_png and Path(svg_png).exists():
        w = Image.open(svg_png).convert("RGB")
        w.thumbnail((1200, 640))
        im.paste(w, ((W - w.width) // 2, 74))
    im.save(sciezka)


def slajd_sila(sila, uwaga, sciezka):
    im, d = plotno()
    d.text((60, 40), "Siła walut", font=F["h1"], fill=BIALY)
    srodek, skala = W // 2 + 40, 42
    y = 120
    for wal, v in sila:
        d.text((120, y), wal, font=F["h2"], fill=BIALY)
        d.line([srodek, y - 4, srodek, y + 40], fill=SZARY, width=2)
        x2 = srodek + v * skala
        d.rounded_rectangle([min(srodek, x2), y + 4, max(srodek, x2), y + 32], radius=6, fill=ZIEL if v >= 0 else CZERW)
        d.text((W - 170, y), f"{v:+.1f}", font=F["h2"], fill=BIALY)
        y += 56
    if uwaga:
        zawin(d, (60, y + 10), uwaga, F["mały"], W - 120, fill=SZARY, maks_linii=3)
    im.save(sciezka)


def slajd_tekst(tytul, akapity, sciezka):
    im, d = plotno()
    d.text((60, 50), tytul, font=F["h1"], fill=BIALY)
    y = 130
    for a in akapity:
        y = zawin(d, (60, y), a, F["txt"], W - 120, odstep=8) + 18
    im.save(sciezka)


# ---------- lektor ----------
async def _tts(t, plik):
    import edge_tts
    await edge_tts.Communicate(t, GLOS, rate=TEMPO).save(str(plik))


def czas_audio(p):
    o = subprocess.run(["ffprobe", "-v", "error", "-show_entries", "format=duration", "-of", "csv=p=0", str(p)],
                       capture_output=True, text=True)
    return float(o.stdout.strip() or 0)


GLOS_DZIALA = "--bez-glosu" not in ARG


def nagraj(t, plik):
    """Zwraca czas trwania nagrania (s). Bez dostępu do syntezatora – cisza o szacowanej długości."""
    global GLOS_DZIALA
    if GLOS_DZIALA:
        for proba in range(3):
            try:
                asyncio.run(_tts(t, plik))
                if plik.exists() and plik.stat().st_size > 1000:
                    return czas_audio(plik)
            except Exception as e:
                print("TTS błąd:", e)
        GLOS_DZIALA = False
        print("Syntezator mowy niedostępny – dalej bez lektora.")
    sek = max(3.0, len(t.split()) / 2.5)
    subprocess.run(["ffmpeg", "-y", "-loglevel", "error", "-f", "lavfi", "-i", "anullsrc=r=24000:cl=mono",
                    "-t", f"{sek:.2f}", "-c:a", "libmp3lame", str(plik)], check=True)
    return sek


# ---------- montaż ----------
class Scena:
    def __init__(self, nazwa, rysuj, mowa_txt):
        self.nazwa, self.rysuj, self.mowa = nazwa, rysuj, mowa_txt
        self.mp4 = None


def renderuj(sc, kat):
    png, mp3, wav, mp4 = (kat / f"{sc.nazwa}{e}" for e in (".png", ".mp3", ".wav", ".mp4"))
    if mp4.exists():
        sc.mp4 = mp4
        return
    sc.rysuj(png)
    t = mowa(sc.mowa)
    (kat / f"{sc.nazwa}.txt").write_text(t, encoding="utf-8")
    dl = nagraj(t, mp3)
    klatki = math.ceil((dl + 0.9) * FPS)
    D = klatki / FPS
    tmp = kat / f"{sc.nazwa}.tmp.mp4"
    subprocess.run(["ffmpeg", "-y", "-loglevel", "error", "-framerate", str(FPS), "-i", str(png), "-i", str(mp3),
                    "-filter_complex",
                    f"[0:v]format=yuv420p,loop=-1:1,trim=duration={D:.4f},fade=t=in:st=0:d=0.25,"
                    f"fade=t=out:st={D - 0.25:.4f}:d=0.25,setpts=PTS-STARTPTS[v];"
                    f"[1:a]adelay=300|300,apad,atrim=duration={D:.4f},aresample=44100,"
                    f"aformat=channel_layouts=mono[a]",
                    "-map", "[v]", "-map", "[a]", "-c:v", "libx264", "-preset", "veryfast", "-crf", "24",
                    "-pix_fmt", "yuv420p", "-r", str(FPS), "-c:a", "aac", "-b:a", "96k", "-ar", "44100",
                    "-movflags", "+faststart", str(tmp)], check=True)
    tmp.rename(mp4)
    sc.mp4 = mp4


def sklej(sceny, wynik):
    lista = wynik.with_suffix(".txt")
    lista.write_text("".join(f"file '{s.mp4.resolve()}'\n" for s in sceny), encoding="utf-8")
    tmp = wynik.with_name(wynik.stem + ".tmp.mp4")
    subprocess.run(["ffmpeg", "-y", "-loglevel", "error", "-f", "concat", "-safe", "0", "-i", str(lista),
                    "-c", "copy", "-movflags", "+faststart", str(tmp)], check=True)
    tmp.rename(wynik)
    return czas_audio(wynik)


# ---------- scenariusz ----------
def svg_do_png(svg, plik):
    if not svg:
        return None
    s = plik.with_suffix(".svg")
    s.write_text(svg, encoding="utf-8")
    subprocess.run(["rsvg-convert", "-b", "white", "-w", "1200", str(s), "-o", str(plik)], check=True)
    return plik


def kiedy_krotko(k):
    b = k["kol"][1][1] if len(k["kol"]) > 1 else ""
    return b


def mowa_karta(k, pelna=False):
    kier, kiedy, dokad = (k["kol"] + [["", "", ""]] * 3)[:3]
    t = [f"{k['para']}. {k['akcja']}."]
    t.append(f"Kierunek: {kier[1]}.")
    t.append(f"Najbliższy dzień zmiany: {kiedy[1]}.")
    if dokad[1] and dokad[1] != "brak celu":
        t.append(f"Najbliższy cel: {dokad[1]}. {dokad[2]}.")
    if k["zlecenie"]:
        t.append(f"Zlecenie: {k['zlecenie']}.")
    if k["co"]:
        co = k["co"] if pelna else re.split(r"(?<=\.)\s", k["co"])[0]
        t.append(co)
    return " ".join(t)


def mowa_wykres(k):
    kier, kiedy, dokad = (k["kol"] + [["", "", ""]] * 3)[:3]
    t = [f"Wykres {k['para']}. Fale: {kier[2]}.", f"Czas: {kiedy[2]}."]
    if k["braki"]:
        t.append("Czego brakuje: " + "; ".join(b.split(":")[0] for b in k["braki"]) + ".")
        t.append(k["braki"][0].split(":", 1)[1].strip())
    if k["uniewaznij"]:
        t.append(re.split(r"\.\s", k["uniewaznij"])[0] + ".")
    return " ".join(t)


def tydzien_zakres(r):
    m = re.match(r"(\d{1,2})\.(\d{1,2})\s*–\s*(\d{1,2})\.(\d{1,2})\.(\d{4})", r["tydzien"] or "")
    if m:
        rok = int(m[5])
        return dt.date(rok, int(m[2]), int(m[1])), dt.date(rok, int(m[4]), int(m[3]))
    p = r["data_raportu"] + dt.timedelta(days=(7 - r["data_raportu"].weekday()) % 7 or 7)
    return p, p + dt.timedelta(days=4)


def dni_zmiany_wiersze(r, od, do):
    """Dni zmiany z kart par (najbliższy) i z dni_zmiany.json – bez powtórzeń para/dzień."""
    dni, byly = {}, set()
    for k in r["karty"]:
        if len(k["kol"]) < 2:
            continue
        m = re.match(r"(?:pn|wt|śr|cz|pt|sb|nd) (\d{1,2})\.(\d{1,2})", k["kol"][1][1])
        if not m:
            continue
        d = dt.date(od.year if int(m[2]) >= od.month or od.month < 12 else od.year + 1, int(m[2]), int(m[1]))
        if od <= d <= do + dt.timedelta(days=2):
            pow_ = re.findall(r"(Henka-Bi – [^;·(]+|T\d'?)", k["kol"][1][2])
            pow_ = [re.sub(r" od .*", "", x.replace("Henka-Bi – ", "")).strip() for x in pow_[:2]]
            dni.setdefault(d, []).append(f"{k['para']} ({', '.join(dict.fromkeys(pow_)) or 'czas'})")
            byly.add((k["para"], d))
    for sym, lst in r["dni_zmiany"].items():
        for e in lst:
            try:
                d = dt.date.fromisoformat(e["data"][:10])
            except Exception:
                continue
            if od <= d <= do + dt.timedelta(days=2) and (sym.replace("=X", ""), d) not in byly:
                dni.setdefault(d, []).append(f"{sym.replace('=X', '')} ({e['tekst']})")
                byly.add((sym.replace("=X", ""), d))
    wiersze = []
    for d, v in sorted(dni.items()):
        etk = f"{['pn', 'wt', 'śr', 'cz', 'pt', 'sb', 'nd'][d.weekday()]} {d.day:02d}.{d.month:02d}"
        for i in range(0, len(v), 3):
            wiersze.append([etk if i == 0 else "", "; ".join(v[i:i + 3])])
    return wiersze


def mowa_dni(wiersze):
    if not wiersze:
        return "W tym tygodniu skaner nie wyznaczył dni zmiany."
    cz, ost = [], None
    for w in wiersze:
        pary = re.sub(r' [(][^)]*[)]', '', w[1])
        if w[0]:
            cz.append(f"{w[0]}: {pary}")
        else:
            cz[-1] += "; " + pary
    return "Dni zmiany w tym tygodniu. " + ". ".join(cz) + ". W te dni trend może się odwrócić albo przyspieszyć."


def makro_mowa(wiersze, ile=8):
    if not wiersze:
        return "W tym tygodniu brak ważnych publikacji."
    dni = {}
    for w in wiersze[:ile]:
        kiedy = re.sub(r" \d{1,2}:\d{2}$", "", w[0])
        dni.setdefault(kiedy, []).append(f"{w[2]}, {WALUTY_KTO.get(w[1], w[1])}" if w[2][0].islower()
                                         else f"{w[2]} dla {WALUTY_KTO.get(w[1], w[1])}")
    cz = [f"{k}: " + "; ".join(v) for k, v in dni.items()]
    reszta = len(wiersze) - ile
    return ("Ważne publikacje. " + ". ".join(cz) + "." + (f" I jeszcze {reszta} innych – są na ekranie." if reszta > 0 else "")
            + " Przed publikacją dla waluty pary nie otwieraj nowej pozycji.")


def wyniki_tygodnia(r, od):
    wiersze, suma = [], 0.0
    for nazwa, poz in r["dzienniki"]:
        for p in poz:
            dz = (p.get("data_zamkniecia") or "")[:10]
            if p.get("otwarta") or dz.startswith("0001") or not dz:
                continue
            try:
                d = dt.date.fromisoformat(dz)
            except ValueError:
                continue
            if d >= od - dt.timedelta(days=9):
                rr = float(p.get("r") or 0)
                suma += rr
                wiersze.append([p["symbol"].replace("=X", ""), nazwa, p.get("kierunek", ""), p.get("wynik", "") or "—",
                                (f"{rr:+.2f} R", ZIEL if rr > 0 else CZERW if rr < 0 else BIALY)])
    otwarte = [p for _, poz in r["dzienniki"] for p in poz if p.get("otwarta") and not p.get("anulowana")]
    return wiersze, suma, otwarte


def scenariusz(r, kat):
    od, do = tydzien_zakres(r)
    karty = r["karty"]
    g1 = [k for k in karty if grupa(k) == 1]
    g2 = [k for k in karty if grupa(k) == 2]
    g3 = [k for k in karty if grupa(k) == 3]
    S = {}

    def sc(nazwa, rysuj, txt):
        S[nazwa] = Scena(nazwa, rysuj, txt)
        return nazwa

    zakres_mowa = f"od {data_mowa(od.day, od.month)} do {data_mowa(do.day, do.month)}"
    for w, n in (("krótka", "k"), ("średnia", "s"), ("długa", "d")):
        sc(f"00_tytul_{n}", lambda p, w=w: slajd_tytul(r, w, p),
           f"Okazje na wykresie dziennym, tydzień {zakres_mowa}. Wersja {w}. Dane z ostatniego zamknięcia dziennego przed weekendem.")

    # podsumowanie sytuacji
    wiersze = []
    for k in g1:
        z = k["zlecenie"] or "—"
        wiersze.append([k["para"], (k["akcja"], kolor_akcji(k["akcja"])), "cel " + (k["kol"][2][1] if len(k["kol"]) > 2 else ""),
                        "zmiana " + (k["kol"][1][1] if len(k["kol"]) > 1 else "")])
    if g1:
        txt = (f"Do handlu na wykresie dziennym jest {len(g1)} {'sytuacja' if len(g1) == 1 else 'sytuacje' if len(g1) < 5 else 'sytuacji'}: "
               + "; ".join(f"{k['para']}: {k['akcja']}" for k in g1) + ".")
    else:
        txt = "W tym tygodniu skaner nie widzi sytuacji do handlu na wykresie dziennym. Czekanie też jest decyzją."
    pom = r["pomysl_tytul"]
    if pom:
        txt += " Pomysł tygodnia dla początkującego: " + pom[0].lower() + pom[1:] + "."
        if len(r["pomysl"]) > 1 and "Najbliżej" in " ".join(r["pomysl"]):
            txt += " " + [p for p in r["pomysl"] if "Najbliżej" in p][0]
    sc("01_przeglad", lambda p: slajd_lista("Sytuacje do handlu (D1)", wiersze or [["brak sytuacji", "", "", ""]], p,
                                            kolumny=[60, 240, 640, 960],
                                            podtytul=f"Tydzień {r['tydzien']} · {pom}",
                                            dopisek="\n".join(r["pomysl"][1:] + ([r["sila_uwaga"]] if r["sila_uwaga"] else []))), txt)

    for i, k in enumerate(karty):
        n = re.sub(r"\W", "", k["para"])
        sc(f"10_{n}_karta_k", lambda p, k=k: slajd_karta(k, p), mowa_karta(k, pelna=False))
        sc(f"10_{n}_karta_p", lambda p, k=k: slajd_karta(k, p), mowa_karta(k, pelna=True))
        sc(f"11_{n}_wykres", lambda p, k=k, n=n: slajd_wykres(k, p, svg_do_png(k["svg"], kat / f"{n}_svg.png")),
           mowa_wykres(k))

    dni = dni_zmiany_wiersze(r, od, do)
    sc("20_dni", lambda p: slajd_lista("Dni zmiany (Henka-Bi, T1–T4)", dni or [["—", "brak"]], p, kolumny=[60, 230]),
       mowa_dni(dni))

    waluty_g1 = {k["para"][:3] for k in g1} | {k["para"][3:6] for k in g1}
    makro_g1 = [w for w in r["makro"] if w[1] in waluty_g1] or r["makro"][:6]
    rysuj_makro = lambda rows: (lambda p: slajd_lista("Ważne publikacje (czas polski)", rows or [["—", "", "brak"]], p,
                                                      kolumny=[60, 290, 390, 960, 1110]))
    sc("21_makro_k", rysuj_makro(makro_g1), makro_mowa(makro_g1, 6))
    sc("21_makro_p", rysuj_makro(r["makro"]), makro_mowa(r["makro"], 12))
    sc("22_sila", lambda p: slajd_sila(r["sila"], r["sila_uwaga"], p),
       ("Siła walut. Najmocniejsze: " + ", ".join(f"{WALUTY.get(w, w)} {v:+.1f}".replace(".", ",") for w, v in r["sila"][:2])
        + ". Najsłabsze: " + ", ".join(f"{WALUTY.get(w, w)} {v:+.1f}".replace(".", ",") for w, v in r["sila"][-2:]) + ". "
        + r["sila_uwaga"].split(";")[0] + ".") if r["sila"] else "Brak danych o sile walut.")

    wyn, suma, otwarte = wyniki_tygodnia(r, od)
    otw_w = [[p["symbol"].replace("=X", ""), p.get("interwal", ""), p.get("kierunek", ""),
              "czeka na wejście" if p.get("oczekuje") else "otwarta", f"SL {p.get('sl', 0):.5g}"] for p in otwarte]
    txt_w = (f"Wyniki sygnałów z ostatniego tygodnia: {len(wyn)} zamkniętych, razem {suma:+.1f} R.".replace(".", ",", 1)
             if wyn else "W ostatnim tygodniu żaden sygnał nie został zamknięty.")
    txt_w += f" Otwartych lub czekających sygnałów na papierze: {len(otwarte)}."
    if r["moje"]:
        txt_w += f" Twoich zapisanych transakcji: {len(r['moje'])}."
    sc("30_wyniki", lambda p: slajd_lista("Ostatni tydzień – sygnały skanera", (wyn + [["", "", "", "", ""]] + otw_w)[:16] or [["brak", "", "", "", ""]],
                                          p, kolumny=[60, 230, 330, 520, 900],
                                          podtytul="Zamknięte (R) i otwarte / czekające sygnały z dziennika – na papierze."), txt_w)

    for w, n in (("krótka", "k"), ("średnia", "s"), ("długa", "d")):
        sc(f"90_koniec_{n}", lambda p: slajd_tekst("Na koniec", [
            "Wejście dopiero po potwierdzeniu z H4 – skaner wyśle „WEJDŹ TERAZ” na Telegram.",
            "Przed wejściem sprawdź kalendarz publikacji. Pozycja na weekend może otworzyć się z luką.",
            "Po wejściu: /wszedlem PARA – skaner poprowadzi pozycję (TP1, stop na wejście, TP2).",
            "To materiał do nauki metody, nie porada inwestycyjna."], p),
           "Na koniec. Wchodź dopiero po potwierdzeniu z wykresu czterogodzinnego – skaner wyśle wiadomość wejdź teraz. "
           "Sprawdź kalendarz publikacji. Po wejściu wpisz w Telegramie komendę wszedłem i nazwę pary. Udanego tygodnia.")

    pk = lambda k: re.sub(r"\W", "", k["para"])
    wersje = {
        # wersja krótka wyłączona na życzenie (13.12.2026) – żeby wrócić, odkomentuj:
        # "krotka": ["00_tytul_k", "01_przeglad"] + [f"10_{pk(k)}_karta_k" for k in g1] + ["20_dni", "21_makro_k", "90_koniec_k"],
        "srednia": ["00_tytul_s", "01_przeglad"]
                   + sum(([f"10_{pk(k)}_karta_p", f"11_{pk(k)}_wykres"] for k in g1), [])
                   + [f"10_{pk(k)}_karta_k" for k in g2] + ["22_sila", "20_dni", "21_makro_k", "90_koniec_s"],
        "dluga": ["00_tytul_d", "30_wyniki", "01_przeglad"]
                 + sum(([f"10_{pk(k)}_karta_p", f"11_{pk(k)}_wykres"] for k in g1 + g2), [])
                 + sum(([f"10_{pk(k)}_karta_k", f"11_{pk(k)}_wykres"] for k in g3), [])
                 + ["22_sila", "20_dni", "21_makro_p", "90_koniec_d"],
    }
    return S, wersje


# ---------- Telegram ----------
def telegram(sciezka, podpis):
    tok, chat = os.environ.get("ICHIMOKU_TELEGRAM_TOKEN"), os.environ.get("ICHIMOKU_TELEGRAM_CHAT")
    if not tok or not chat:
        print("Brak sekretów Telegram – pomijam wysyłkę.")
        return
    import requests
    url = f"https://api.telegram.org/bot{tok}"
    if sciezka.stat().st_size > 49 * 1024 * 1024:
        requests.post(f"{url}/sendMessage", data={"chat_id": chat, "text": podpis + "\n(plik za duży na Telegram – "
                                                  "pobierz z GitHub: Actions → ostatni przebieg → Artifacts)"}, timeout=60)
        return
    with open(sciezka, "rb") as f:
        o = requests.post(f"{url}/sendVideo", data={"chat_id": chat, "caption": podpis, "supports_streaming": "true",
                                                    "width": W, "height": H},
                          files={"video": (sciezka.name, f, "video/mp4")}, timeout=600)
    print("Telegram:", o.status_code, o.text[:200])


def main():
    r = dane()
    kat = OUT / "sceny"
    if OUT.exists() and "--zostaw" not in ARG:
        shutil.rmtree(OUT)
    kat.mkdir(parents=True, exist_ok=True)
    S, wersje = scenariusz(r, kat)
    if "--klatki" in ARG:
        for n, s in S.items():
            s.rysuj(kat / f"{n}.png")
            (kat / f"{n}.txt").write_text(mowa(s.mowa), encoding="utf-8")
        print("Klatki w", kat)
        return
    potrzebne = sorted({n for v in wersje.values() for n in v})
    for n in potrzebne:
        renderuj(S[n], kat)
    od, do = tydzien_zakres(r)
    nazwy = {"krotka": "krótka (2–4 min)", "srednia": "średnia (5–8 min)", "dluga": "długa (10–15 min)"}
    pliki = []
    for w, lista in wersje.items():
        plik = OUT / f"okazje_D1_{od.isoformat()}_{w}.mp4"
        dl = sklej([S[n] for n in lista], plik)
        print(f"{plik.name}: {dl / 60:.1f} min, {plik.stat().st_size / 1e6:.1f} MB")
        pliki.append((plik, f"🎬 Okazje D1 · tydzień {r['tydzien']} · wersja {nazwy[w]} · {dl / 60:.0f} min"
                      + ("" if GLOS_DZIALA else " · bez lektora (syntezator niedostępny)")))
    if "--bez-wysylki" not in ARG:
        for plik, podpis in pliki:
            telegram(plik, podpis)


if __name__ == "__main__":
    main()
