package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"

	"github.com/nimazerobit/pixelmemebot/internal/bot"
	"github.com/nimazerobit/pixelmemebot/internal/config"
	"github.com/nimazerobit/pixelmemebot/internal/database"
	"github.com/nimazerobit/pixelmemebot/internal/services"
	"github.com/nimazerobit/pixelmemebot/internal/session"
	"github.com/nimazerobit/pixelmemebot/internal/voice"
)

func main() {
	cfgStore, err := config.NewStore(".env", "config/texts.json")
	if err != nil {
		log.Fatalf("failed to load config/texts: %v", err)
	}
	cfg := cfgStore.Config()

	db, err := database.Open(cfg.DBPath)
	if err != nil {
		log.Fatalf("failed to open sqlite database: %v", err)
	}
	defer db.Close()

	userRepo := database.NewUserRepository(db)
	memeRepo := database.NewMemeRepository(db)
	statusRepo := database.NewStatusRepository(db)

	userSvc := services.NewUserService(userRepo)
	memeSvc := services.NewMemeService(memeRepo)
	statusSvc := services.NewStatusService(statusRepo)

	limits := cfgStore.Limits()
	httpClient, err := config.NewHTTPClient(limits.TelegramProxy, 60*time.Second)
	if err != nil {
		log.Fatalf("failed to configure proxy: %v", err)
	}
	if limits.TelegramProxy != "" {
		log.Printf("Using Telegram API proxy")
	}

	b, err := gotgbot.NewBot(cfg.BotToken, &gotgbot.BotOpts{
		BotClient: &gotgbot.BaseBotClient{
			Client: *httpClient,
		},
	})
	if err != nil {
		log.Fatalf("failed to create bot: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	voiceWorker := voice.NewWorker(b, cfgStore, httpClient)
	go voiceWorker.Run(ctx)

	sessions := session.NewStore()
	handler := bot.NewHandler(cfgStore, userSvc, memeSvc, statusSvc, sessions, voiceWorker)

	dispatcher := ext.NewDispatcher(&ext.DispatcherOpts{
		Error: func(b *gotgbot.Bot, ctx *ext.Context, err error) ext.DispatcherAction {
			log.Printf("update error: %v", err)
			return ext.DispatcherActionNoop
		},
		MaxRoutines: ext.DefaultMaxRoutines,
	})
	handler.Register(dispatcher)
	if err := handler.SetCommands(b); err != nil {
		log.Printf("failed to set bot commands: %v", err)
	} else {
		log.Printf("Bot commands updated (%d commands)", len(handler.PublicBotCommands()))
	}

	updater := ext.NewUpdater(dispatcher, nil)
	if err := updater.StartPolling(b, &ext.PollingOpts{
		DropPendingUpdates: false,
	}); err != nil {
		log.Fatalf("failed to start polling: %v", err)
	}

	log.Printf("Bot started as @%s", b.User.Username)

	<-ctx.Done()
	log.Println("Shutting down...")
	_ = updater.Stop()
}
