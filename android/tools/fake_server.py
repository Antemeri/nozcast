"""
Faux serveur Nozcast pour essayer l'appli sur l'émulateur, sans vrai serveur ni vraies données.

Python 3 seulement, aucune dépendance. Usage (depuis le dossier android/) :

    python tools/fake_server.py              # compte administrateur
    set FAKE_MEMBER=1 && python tools/fake_server.py   # compte membre (PowerShell : $env:FAKE_MEMBER = "1")

Il écoute sur le port 8080 de toutes les interfaces ; l'émulateur le voit sur http://10.0.2.2:8080.
Jeton accepté : noz_example. Les requêtes reçues s'affichent dans la console.
Toutes les données sont inventées (podcast « L'Heure du Phare », de « Radio Phare »).
"""
import json
import os
import struct
import zlib
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import parse_qs, urlparse

TOKEN = "noz_example"
PORT = 8080
MEMBER = os.environ.get("FAKE_MEMBER") == "1"


def wav(seconds=120, rate=8000):
    """Deux minutes de silence : de quoi tester la lecture, les sauts et les chapitres."""
    data = b"\x00\x00" * seconds * rate
    header = (b"RIFF" + struct.pack("<I", 36 + len(data)) + b"WAVEfmt "
              + struct.pack("<IHHIIHH", 16, 1, 1, rate, rate * 2, 2, 16)
              + b"data" + struct.pack("<I", len(data)))
    return header + data


def png(size=256, color=(30, 120, 200)):
    """Une pochette unie, en PNG écrit à la main (pas besoin de bibliothèque d'images)."""
    row = b"\x00" + bytes(color) * size
    raw = row * size

    def chunk(kind, body):
        crc = zlib.crc32(kind + body) & 0xFFFFFFFF
        return struct.pack(">I", len(body)) + kind + body + struct.pack(">I", crc)

    return (b"\x89PNG\r\n\x1a\n"
            + chunk(b"IHDR", struct.pack(">IIBBBBB", size, size, 8, 2, 0, 0, 0))
            + chunk(b"IDAT", zlib.compress(raw))
            + chunk(b"IEND", b""))


AUDIO = wav()
COVER = png()

PODCAST = dict(
    id=1, title="L'Heure du Phare", cover_url="/api/v1/podcasts/1/cover",
    paused=False, subscribed=True, download_mode="auto", max_new_per_check=3,
    check_every_minutes=0, groups_enabled=True, episode_count=3, downloaded_count=3,
    to_hear_count=3, author="Radio Phare", link="https://example.org", language="fr",
    feed_url="https://example.org/feed.xml", downloaded_bytes=3_400_000_000,
    pending_count=0, failed_count=0, last_checked_at="2026-12-17T21:51:00Z", description="",
)


def episode(i):
    return dict(
        id=i, podcast_id=1, podcast_title=PODCAST["title"], title=f"2 heures au large {i}",
        published_at=f"2026-12-1{i}T08:00:00Z", duration_seconds=120.0,
        image_url="/api/v1/episodes/1/image", state="downloaded", listening="unplayed",
        position_seconds=0.0, audio_url=f"/api/v1/episodes/{i}/audio", audio_type="audio/wav",
        size=len(AUDIO), season=2, number=10 + i, has_chapters=(i == 1), has_transcript=(i == 1),
        group={"id": 1, "name": "Les Veilleurs"} if i < 3 else {"id": 2, "name": "Hors-série"},
    )


EPISODES = [episode(1), episode(2), episode(3)]
GROUPS = [
    dict(id=1, name="Les Veilleurs", download_mode=None, episodes=2),
    dict(id=2, name="Hors-série", download_mode="manual", episodes=1),
]
CHAPTERS = [
    dict(start_seconds=0, title="Introduction"),
    dict(start_seconds=45, title="Le ravitaillement"),
    dict(start_seconds=90, title="Trois erreurs"),
]
TRANSCRIPT = [
    dict(start_seconds=0, end_seconds=20, speaker="Anne", text="Bonjour et bienvenue au large."),
    dict(start_seconds=60, speaker="Luc", text="Merci Anne, parlons du ravitaillement."),
    dict(text="Un passage sans horaires."),
]
STATUS = dict(
    version="1.4.0", podcast_count=1, paused_count=0, episode_count=3, downloaded_count=3,
    pending_count=0, failed_count=0, feed_error_count=0, downloaded_bytes=3_400_000_000,
    free_bytes=212_000_000_000,
)


class Handler(BaseHTTPRequestHandler):
    def reply(self, code, body, kind="application/json"):
        if not isinstance(body, bytes):
            body = json.dumps(body).encode()
        self.send_response(code)
        self.send_header("Content-Type", kind)
        self.send_header("Content-Length", str(len(body)))
        self.send_header("Accept-Ranges", "bytes")
        self.end_headers()
        self.wfile.write(body)

    def authorised(self):
        ok = self.headers.get("Authorization") == f"Bearer {TOKEN}"
        print(f"{self.command} {self.path}{'' if ok else '  (jeton refusé)'}", flush=True)
        if not ok:
            self.reply(401, dict(error="jeton"))
        return ok

    def audio(self):
        rng = self.headers.get("Range")
        if not rng:
            return self.reply(200, AUDIO, "audio/wav")
        start, end = rng.replace("bytes=", "").split("-")
        start, end = int(start), int(end) if end else len(AUDIO) - 1
        body = AUDIO[start:end + 1]
        self.send_response(206)
        self.send_header("Content-Type", "audio/wav")
        self.send_header("Content-Range", f"bytes {start}-{end}/{len(AUDIO)}")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def do_GET(self):
        if not self.authorised():
            return
        url = urlparse(self.path)
        path = url.path
        if path.endswith("/cover") or path.endswith("/image"):
            return self.reply(200, COVER, "image/png")
        if path.endswith("/audio"):
            return self.audio()
        if path == "/api/v1/me":
            return self.reply(200, dict(id=1, name="alice", is_admin=not MEMBER))
        if path == "/api/v1/directory" and MEMBER:
            return self.reply(403, dict(error="réservé aux administrateurs"))
        if path == "/api/v1/status":
            return self.reply(200, STATUS)
        if path == "/api/v1/podcasts":
            return self.reply(200, dict(podcasts=[PODCAST]))
        if path == "/api/v1/podcasts/1":
            return self.reply(200, PODCAST)
        if path == "/api/v1/podcasts/1/groups":
            return self.reply(200, dict(groups=GROUPS))
        if path == "/api/v1/episodes":
            group = parse_qs(url.query).get("group_id", [None])[0]
            found = [e for e in EPISODES if group is None
                     or (group == "-1" and not e["group"])
                     or (e["group"] and str(e["group"]["id"]) == group)]
            return self.reply(200, dict(episodes=found, total=len(found)))
        if path == "/api/v1/episodes/1/chapters":
            return self.reply(200, dict(chapters=CHAPTERS))
        if path == "/api/v1/episodes/1/transcript":
            return self.reply(200, dict(segments=TRANSCRIPT))
        if path.startswith("/api/v1/episodes/"):
            return self.reply(200, EPISODES[int(path.rsplit("/", 1)[1]) - 1])
        if path == "/api/v1/queue":
            return self.reply(200, dict(episodes=[], total=0))
        if path == "/api/v1/progress":
            return self.reply(200, dict(progress=[], revision=0))
        self.reply(404, dict(error="inconnu"))

    def do_PATCH(self):
        body = json.loads(self.rfile.read(int(self.headers.get("Content-Length", 0))) or b"{}")
        if not self.authorised():
            return
        print(f"  corps : {body}", flush=True)
        if MEMBER:
            return self.reply(403, dict(error="réservé aux administrateurs"))
        PODCAST.update(body)
        self.reply(200, PODCAST)

    def do_POST(self):
        body = self.rfile.read(int(self.headers.get("Content-Length", 0)))
        if not self.authorised():
            return
        path = urlparse(self.path).path
        if path.startswith("/api/v1/podcasts") and MEMBER:
            return self.reply(403, dict(error="réservé aux administrateurs"))
        if path.endswith("/unsubscribe"):
            PODCAST.update(subscribed=False, paused=True)
            return self.reply(200, PODCAST)
        if path.endswith("/subscribe"):
            PODCAST.update(subscribed=True, paused=False)
            return self.reply(200, PODCAST)
        if path.endswith("/download-all"):
            return self.reply(200, dict(queued=12))
        if path.endswith("/refresh"):
            return self.reply(200, PODCAST)
        if path == "/api/v1/podcasts":
            # Une adresse qui contient « bad » imite un flux illisible.
            return self.reply(422, dict(error="flux illisible")) if b"bad" in body else self.reply(201, PODCAST)
        self.reply(200, dict(progress=[], revision=0))  # positions d'écoute envoyées par l'appli

    do_PUT = do_POST

    def log_message(self, *args):
        pass


if __name__ == "__main__":
    print(f"Faux serveur Nozcast sur le port {PORT} ({'membre' if MEMBER else 'administrateur'}), jeton {TOKEN}", flush=True)
    ThreadingHTTPServer(("0.0.0.0", PORT), Handler).serve_forever()
