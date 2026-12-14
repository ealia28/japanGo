// Package tg adapts the real Telegram Bot API to the application's Sender.
package tg

import (
	"context"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"

	"japango/internal/app"
)

type Sender struct {
	bot *bot.Bot
}

func NewSender(b *bot.Bot) *Sender { return &Sender{bot: b} }

func (s *Sender) SendMessage(ctx context.Context, chatID int64, text string, kb app.Keyboard) error {
	params := &bot.SendMessageParams{ChatID: chatID, Text: text}
	if len(kb) > 0 {
		markup := &models.InlineKeyboardMarkup{}
		for _, row := range kb {
			var buttons []models.InlineKeyboardButton
			for _, b := range row {
				buttons = append(buttons, models.InlineKeyboardButton{Text: b.Text, CallbackData: b.Data})
			}
			markup.InlineKeyboard = append(markup.InlineKeyboard, buttons)
		}
		params.ReplyMarkup = markup
	}
	_, err := s.bot.SendMessage(ctx, params)
	return err
}

func (s *Sender) AnswerCallback(ctx context.Context, callbackID string) error {
	_, err := s.bot.AnswerCallbackQuery(ctx, &bot.AnswerCallbackQueryParams{CallbackQueryID: callbackID})
	return err
}

func (s *Sender) SendPhoto(ctx context.Context, chatID int64, photoURL, caption string) error {
	_, err := s.bot.SendPhoto(ctx, &bot.SendPhotoParams{
		ChatID:  chatID,
		Photo:   &models.InputFileString{Data: photoURL},
		Caption: caption,
	})
	return err
}
