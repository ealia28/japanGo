// Package i18n holds every user-facing message in Russian and English.
package i18n

type Lang string

const (
	RU Lang = "ru"
	EN Lang = "en"
)

type Key string

const (
	ChooseLanguage Key = "choose_language"
	Terms          Key = "terms"
	AcceptTerms    Key = "accept_terms"
	AskName        Key = "ask_name"
	BadName        Key = "bad_name"
	AskPhone       Key = "ask_phone"
	BadPhone       Key = "bad_phone"
	Ready          Key = "ready"
	WelcomeBack    Key = "welcome_back"
	RequestAck     Key = "request_ack"
	ListingCard    Key = "listing_card" // format: title, price
	ReadFailed     Key = "read_failed"
	ListingGone    Key = "listing_gone"
	NotSupported   Key = "not_supported"
	InvalidLink    Key = "invalid_link"

	DuplicateRequest  Key = "duplicate_request"  // format: request number
	RejectProhibited  Key = "reject_prohibited"  // format: request number
	RejectUnavailable Key = "reject_unavailable" // format: request number
	RejectOther       Key = "reject_other"       // format: request number, reason

	QuoteTitle            Key = "quote_title"
	QuoteListing          Key = "quote_listing"
	QuoteService          Key = "quote_service"
	QuoteTransit          Key = "quote_transit"
	QuoteDomestic         Key = "quote_domestic"
	QuoteDomesticIncluded Key = "quote_domestic_included"
	QuoteDomesticDeferred Key = "quote_domestic_deferred"
	QuoteTotal            Key = "quote_total"
	QuoteCurrencies       Key = "quote_currencies"
	QuoteValid            Key = "quote_valid"
	BtnBuy                Key = "btn_buy"
	BtnCancel             Key = "btn_cancel"
	BtnRenew              Key = "btn_renew"
	QuoteExpired          Key = "quote_expired"
	QuoteCancelled        Key = "quote_cancelled"
	QuoteGone             Key = "quote_gone"
	RatesUnavailable      Key = "rates_unavailable"
	ChooseMethod          Key = "choose_method"
	MethodUSDT            Key = "method_u_s_d_t"
	MethodRUB             Key = "method_r_u_b"
	MethodCNY             Key = "method_c_n_y"
	MethodChosen          Key = "method_chosen"
	CheckoutLeft          Key = "checkout_left"
	BtnBack               Key = "btn_back"
	BtnChangeMethod       Key = "btn_change_method"
)

// TermsVersion identifies the Terms text below; bump it whenever the text changes
// so each Customer's acceptance stays tied to the version they saw.
// draft-1 is a placeholder pending legal review.
const TermsVersion = "draft-1"

var catalog = map[Lang]map[Key]string{
	RU: {
		ChooseLanguage: "Выберите язык / Choose your language",
		Terms: "Условия JapanGo\n\n" +
			"• Мы выкупаем лоты с японских площадок по вашему запросу.\n" +
			"• Оплата первого платежа — это согласие на выкуп. После выкупа лот вернуть нельзя.\n" +
			"• Если выкуп не удался, мы возвращаем всю оплаченную сумму тем же способом.\n" +
			"• Хранение на складе в Китае бесплатно 60 дней. Дальше — напоминания, платное хранение и, если вы не отвечаете, утилизация с предупреждением за 14 дней.\n\n" +
			"Нажимая кнопку, вы принимаете эти условия.",
		AcceptTerms:           "Принимаю",
		AskName:               "Чтобы оформить покупку, нужны ваши данные. Напишите фамилию и имя полностью, как в документе.",
		BadName:               "Не получилось разобрать имя. Напишите, пожалуйста, фамилию и имя полностью, например: Иван Петров.",
		AskPhone:              "Спасибо! Теперь номер телефона, например: +7 900 123-45-67.",
		BadPhone:              "Не похоже на номер телефона. Напишите его цифрами, например: +7 900 123-45-67.",
		Ready:                 "Готово! Пришлите ссылку на лот с Mercari, и я подготовлю расчёт.",
		WelcomeBack:           "С возвращением! Пришлите ссылку на лот с Mercari, и я подготовлю расчёт.",
		RequestAck:            "Принял ссылку, читаю лот…",
		ListingCard:           "%s\n\nЦена: ¥%s\n\nЭто данные со страницы лота. Оператор проверит состояние, доставку и наличие и пришлёт расчёт.",
		ReadFailed:            "Заявка принята, но страницу лота не удалось прочитать автоматически. Оператор посмотрит лот вручную и пришлёт расчёт.",
		ListingGone:           "По этой ссылке лота нет: он удалён или недоступен. Проверьте ссылку и пришлите её ещё раз.",
		NotSupported:          "Эта площадка или тип страницы пока не поддерживается. Сейчас мы работаем с обычными лотами Mercari (jp.mercari.com).",
		InvalidLink:           "Это не похоже на ссылку на лот Mercari. Пришлите ссылку вида https://jp.mercari.com/item/m12345678901",
		DuplicateRequest:      "Этот лот уже есть в вашей заявке №%d, оператор её рассматривает.",
		RejectProhibited:      "Заявка №%d: к сожалению, этот товар мы выкупить не можем, его нельзя пересылать.",
		RejectUnavailable:     "Заявка №%d: к сожалению, этот лот уже недоступен, выкупить его не получится.",
		RejectOther:           "Заявка №%d: к сожалению, выкупить не получится. Причина: %s",
		QuoteTitle:            "Расчёт по заявке №%d",
		QuoteListing:          "Лот: ¥%s",
		QuoteService:          "Комиссия сервиса: ¥%s",
		QuoteTransit:          "Доставка Япония → Китай: ¥%s",
		QuoteDomestic:         "Доставка по Японии: ¥%s",
		QuoteDomesticIncluded: "Доставка по Японии: включена в цену",
		QuoteDomesticDeferred: "Доставка по Японии: стоимость пока неизвестна, добавим её ко второму платежу",
		QuoteTotal:            "Итого: ¥%s",
		QuoteCurrencies:       "То же в валютах оплаты:",
		QuoteValid:            "Курс зафиксирован, расчёт действует до %s UTC.",
		BtnBuy:                "Купить",
		BtnCancel:             "Отменить",
		BtnRenew:              "Новый расчёт",
		QuoteExpired:          "Расчёт по заявке №%d истёк, курс мог измениться. Получить новый?",
		QuoteCancelled:        "Заявка №%d отменена.",
		QuoteGone:             "Этот расчёт больше не действует.",
		RatesUnavailable:      "Не удалось получить актуальный курс. Попробуйте, пожалуйста, чуть позже.",
		ChooseMethod:          "К оплате ¥%s. Выберите способ оплаты, сумма зафиксирована по курсу из расчёта:",
		MethodUSDT:            "USDT (сеть TRON, TRC-20)",
		MethodRUB:             "Рубли: QR, карта или телефон",
		MethodCNY:             "Юани: Alipay",
		MethodChosen:          "Способ оплаты: %s\nК оплате: %s\n\nРеквизиты для оплаты появятся здесь совсем скоро.",
		CheckoutLeft:          "Оформление отменено. Расчёт по заявке №%d остаётся в силе до %s UTC, вернуться можно кнопкой «Купить» под расчётом.",
		BtnBack:               "Отмена",
		BtnChangeMethod:       "Изменить способ",
	},
	EN: {
		ChooseLanguage: "Выберите язык / Choose your language",
		Terms: "JapanGo Terms\n\n" +
			"• We buy Listings from Japanese Marketplaces at your request.\n" +
			"• Paying the first payment is your agreement to the purchase. A purchased Listing cannot be returned.\n" +
			"• If the purchase fails, we refund everything you paid the same way you paid.\n" +
			"• Storage at the China warehouse is free for 60 days. After that come reminders, paid storage and, if you do not respond, disposal with 14 days' notice.\n\n" +
			"By pressing the button you accept these terms.",
		AcceptTerms:           "I accept",
		AskName:               "To place your order I need a few details. Please write your full name as in your ID.",
		BadName:               "I could not read that name. Please write your full name, for example: John Smith.",
		AskPhone:              "Thank you! Now your phone number, for example: +7 900 123-45-67.",
		BadPhone:              "That does not look like a phone number. Please write it in digits, for example: +7 900 123-45-67.",
		Ready:                 "All set! Send me a Mercari Listing link and I will prepare a Quote.",
		WelcomeBack:           "Welcome back! Send me a Mercari Listing link and I will prepare a Quote.",
		RequestAck:            "Got your link, reading the Listing…",
		ListingCard:           "%s\n\nPrice: ¥%s\n\nThis is the data from the Listing page. An Operator will check the condition, shipping and availability and send you a Quote.",
		ReadFailed:            "Your Request is received, but the Listing page could not be read automatically. An Operator will look at it by hand and send you a Quote.",
		ListingGone:           "There is no Listing at this link: it was removed or is unavailable. Please check the link and send it again.",
		NotSupported:          "This Marketplace or page type is not supported yet. For now we work with regular Mercari Listings (jp.mercari.com).",
		InvalidLink:           "That does not look like a Mercari Listing link. Please send a link like https://jp.mercari.com/item/m12345678901",
		DuplicateRequest:      "This Listing is already in your Request #%d, an Operator is looking at it.",
		RejectProhibited:      "Request #%d: sorry, we cannot buy this item, it cannot be shipped.",
		RejectUnavailable:     "Request #%d: sorry, this Listing is no longer available, so we cannot buy it.",
		RejectOther:           "Request #%d: sorry, we cannot buy this. Reason: %s",
		QuoteTitle:            "Quote for Request #%d",
		QuoteListing:          "Listing: ¥%s",
		QuoteService:          "Service fee: ¥%s",
		QuoteTransit:          "Japan → China transit: ¥%s",
		QuoteDomestic:         "Shipping within Japan: ¥%s",
		QuoteDomesticIncluded: "Shipping within Japan: included in the price",
		QuoteDomesticDeferred: "Shipping within Japan: cost not known yet, we will add it to the second payment",
		QuoteTotal:            "Total: ¥%s",
		QuoteCurrencies:       "The same in payment currencies:",
		QuoteValid:            "The rate is locked, this Quote is valid until %s UTC.",
		BtnBuy:                "Buy",
		BtnCancel:             "Cancel",
		BtnRenew:              "New Quote",
		QuoteExpired:          "The Quote for Request #%d has expired and the rate may have changed. Get a new one?",
		QuoteCancelled:        "Request #%d is cancelled.",
		QuoteGone:             "This Quote is no longer valid.",
		RatesUnavailable:      "Could not get a current exchange rate. Please try again a little later.",
		ChooseMethod:          "To pay: ¥%s. Choose a payment method; the amount is fixed at the rate from your Quote:",
		MethodUSDT:            "USDT (TRON network, TRC-20)",
		MethodRUB:             "Rubles: QR, card or phone",
		MethodCNY:             "Yuan: Alipay",
		MethodChosen:          "Payment method: %s\nAmount due: %s\n\nPayment details will appear here very soon.",
		CheckoutLeft:          "Checkout cancelled. The Quote for Request #%d stays valid until %s UTC; you can come back with the Buy button under the Quote.",
		BtnBack:               "Cancel",
		BtnChangeMethod:       "Change method",
	},
}

// T returns the message in the given language. A Customer who has not chosen a
// language yet (empty or unknown) gets Russian.
func T(lang Lang, key Key) string {
	m, ok := catalog[lang]
	if !ok {
		m = catalog[RU]
	}
	if s, ok := m[key]; ok {
		return s
	}
	return string(key)
}

// declared lists every Key constant. Tests check each one has a message in both
// languages, so a message that was declared but never written cannot ship.
var declared = []Key{
	ChooseMethod,
	MethodUSDT,
	MethodRUB,
	MethodCNY,
	MethodChosen,
	CheckoutLeft,
	BtnBack,
	BtnChangeMethod,
	QuoteTitle,
	QuoteListing,
	QuoteService,
	QuoteTransit,
	QuoteDomestic,
	QuoteDomesticIncluded,
	QuoteDomesticDeferred,
	QuoteTotal,
	QuoteCurrencies,
	QuoteValid,
	BtnBuy,
	BtnCancel,
	BtnRenew,
	QuoteExpired,
	QuoteCancelled,
	QuoteGone,
	RatesUnavailable,
	ChooseLanguage,
	Terms,
	AcceptTerms,
	AskName,
	BadName,
	AskPhone,
	BadPhone,
	Ready,
	WelcomeBack,
	RequestAck,
	ListingCard,
	ReadFailed,
	ListingGone,
	NotSupported,
	InvalidLink,
	DuplicateRequest,
	RejectProhibited,
	RejectUnavailable,
	RejectOther,
}

// Keys lists every declared message key.
func Keys() []Key { return declared }
