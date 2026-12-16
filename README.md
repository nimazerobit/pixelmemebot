# Inline Meme Telegram Bot (Go)
Inline Telegram Meme bot written in Go with SQLite (`modernc.org/sqlite`) and `gotgbot/v2`.

## 🚀 Features
- Admin panel for managing bot and viewing daily and overall reports.
- Show recently used memes at the top of inline results.
- Convert mp3 and other audio/video formats to Telegram voice using `ffmpeg`.
- Force-join and ban system for users.

## 📥 Installation & Setup
1. Clone project:
   ```bash
   git clone https://github.com/nimazerobit/pixelmemebot.git
   cd pixelmemebot
   ```
2. Install `ffmpeg`:
   ```bash
   sudo apt install ffmpeg
   ```
3. Configure:
   - Copy `.env.example` to `.env` and fill in your values.
4. Build & Run:
   ```bash
   go mod tidy
   go run ./cmd/pixelmemebot
   ```

## 🧪 Tests & Benchmarks
```bash
go test -v -race ./...
go test -bench=. -benchmem ./...
```
