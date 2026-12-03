package ui

import "github.com/alanchenchen/suna-app/locales"

func modelDefaultAfterDelete(msg locales.Messages, fallback string) string {
	if fallback == "" {
		return msg.ModelDeleteLastDefault()
	}
	return msg.ModelDeleteDefault(fallback)
}
