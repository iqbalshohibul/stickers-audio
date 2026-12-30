package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"syscall"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/store/sqlstore"
	"go.mau.fi/whatsmeow/types/events"
	waLog "go.mau.fi/whatsmeow/util/log"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := os.MkdirAll("data", 0700); err != nil {
		fmt.Println(err)
		return
	}

	logger := waLog.Stdout("WA-BOT", "INFO", true)

	container, err := sqlstore.New(ctx, "sqlite3",
		"file:data/whatsmeow.db?_foreign_keys=on", logger)
	if err != nil {
		fmt.Println("Database:", err)
		return
	}

	deviceStore, err := container.GetFirstDevice(ctx)
	if err != nil {
		fmt.Println("Device:", err)
		return
	}

	client := whatsmeow.NewClient(deviceStore, logger)

	client.AddEventHandler(func(raw interface{}) {
		evt, ok := raw.(*events.Message)
		if !ok {
			return
		}

		if evt.IsViewOnce || evt.IsViewOnceV2 || evt.IsViewOnceV2Extension {
			return
		}

		fmt.Printf("Pesan masuk | %s | %s | %s\n",
			evt.Info.Chat, evt.Info.Sender, evt.Info.ID)
	})

	var qrChan <-chan whatsmeow.QRChannelItem

	if deviceStore.ID == nil {
		qrChan, err = client.GetQRChannel(ctx)
		if err != nil {
			fmt.Println("QR:", err)
			return
		}
	}

	if err := client.Connect(); err != nil {
		fmt.Println("Connect:", err)
		return
	}
	defer client.Disconnect()

	if qrChan != nil {
		fmt.Println("Menunggu QR WhatsApp...")

		for {
			select {
			case <-ctx.Done():
				return

			case item, ok := <-qrChan:
				if !ok {
					goto connected
				}

				switch item.Event {
				case "code":
					fmt.Println("QR WhatsApp:")
					printQR(item.Code)
				case "success":
					goto connected
				case "error":
					fmt.Println("Pairing error:", item.Error)
					return
				default:
					fmt.Println("Status:", item.Event)
				}
			}
		}
	}

connected:
	fmt.Println("Bot WhatsApp aktif. Tekan Ctrl+C untuk berhenti.")
	<-ctx.Done()
}

func printQR(code string) {
	if _, err := exec.LookPath("qrencode"); err == nil {
		cmd := exec.Command("qrencode", "-t", "ANSIUTF8", code)
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if cmd.Run() == nil {
			return
		}
	}

	fmt.Println(code)
}
