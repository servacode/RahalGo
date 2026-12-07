package server

/*
**الطلبُ الخاصّ — بابان: يُطلب، ويُوثَّق ما اتُّفق عليه.**

(قرارُ المالك ٢٠٢٦-٠٨-٠٩.)
*/

import (
	"context"
	"github.com/servacode/rahalgo/backend/internal/dbtx"
	"github.com/servacode/rahalgo/backend/internal/identity"
	"github.com/servacode/rahalgo/backend/internal/orders"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/servacode/rahalgo/backend/internal/httpx"
	"github.com/servacode/rahalgo/backend/internal/notifications"
	"github.com/servacode/rahalgo/backend/internal/textguard"
)

// handleCreateCustomOrder **الزبونُ يصف ما يريد.**
//
// **ولا أصنافَ ولا سعر** — ولا يُسأل عن متجر: هو يطلب ما ليس في المنصّة.
func (s *Server) handleCreateCustomOrder(w http.ResponseWriter, r *http.Request) {
	// **والطلبُ المخصَّصُ بابٌ مستقلّ** — يُفتح ويُغلق دون العاديّ.
	//
	// **وقبل قراءةِ الجسم** — فلا يُستهلك مفتاحُ تفرّدٍ لبابٍ مغلق.
	if !s.requireLaunch(w, r, launchCustomerCustomOrders) {
		return
	}
	// **والمخصَّصُ يخضع لدوام المنصّة كالعاديّ** — **ومكتبٌ مغلقٌ لا
	// يحضّر طلباً موصوفاً كما لا يحضّر طلباً من متجر.**
	if !s.requireOrdering(w, r) {
		return
	}
	req, err := decode[struct {
		Request     string  `json:"request"`
		AddressText string  `json:"address_text"`
		Lat         float64 `json:"lat"`
		Lng         float64 `json:"lng"`
		// Payment **نقدٌ أو محفظة** — والخصمُ عند التسليم لا عند الطلب.
		Payment string `json:"payment_method"`
		// Notes **ملاحظاتٌ للسائق** — `CAF-07`/`CUST-CUSTOM-019`: كانت
		// تُرسَل ولا تُفكّ فتُهمَل صامتةً، **فيشتري السائقُ بلا تعليماتِ
		// صاحبها.** فتُفكّ الآن وتُخزَّن كالعاديّ (عمودُ `orders.notes`).
		Notes string `json:"notes"`
		// Mode **أمانةٌ أم مشتريات** (قرارُ المالك ٢٠٢٦-١٠-٠٣) — وما عداهما مشتريات.
		Mode string `json:"custom_mode"`
		// PickupLat/Lng **موقعُ الأمانة** (قرارُ المالك ٢٠٢٦-١٠-٣٠) — الزبونُ يحدّده على الخريطة
		// والسائقُ يراه على خريطته. **للأمانة وحدَها** — ويُهمَل في المشتريات (السائقُ يختار
		// من أين يشتري). **واختياريٌّ في الخادم** — فالتطبيقُ القديمُ لا يرسله.
		PickupLat *float64 `json:"pickup_lat"`
		PickupLng *float64 `json:"pickup_lng"`
		// HolderName/HolderPhone **صاحبُ الأمانة ورقمُه** (قرارُ المالك ٢٠٢٦-١٠-٣٠) — يلغي «الخريطة»:
		// الزبونُ لا يعرف أين الأمانة. **إلزاميّان في الأمانة**، ويُهملان في المشتريات.
		HolderName  string `json:"holder_name"`
		HolderPhone string `json:"holder_phone"`
		// LocationRequestID **«اطلب الموقع منه»** — طلبُ موقعٍ أنشأه قبل الإرسال
		// (`POST /my/location-requests`)، **فيُربط بالطلب**: نقطتُه نقطةُ الاستلام الآن أو حين تصل.
		LocationRequestID string `json:"location_request_id"`
		// AmanahDirection **«أبعت» أم «أستقبل»** (قرارُ المالك ٢٠٢٦-١١-١٩) — `send` أو `receive`، وغيابُه
		// `receive` (التطبيقُ القديم). وفي «أبعت» الاسمُ والرقمُ للمستلِم، وموقعُه نقطةُ التسليم.
		AmanahDirection string `json:"amanah_direction"`
		// PhotoIDs **صورُ القائمة أو الغرض** (قرارُ المالك ٢٠٢٦-١١-١١) — ١ إلى ٣ معرّفاتٍ رفعها
		// صاحبُ الطلب قبله (`POST /me/custom-photo`). **اختياريّةٌ، والنصُّ لا يلزم معها.**
		PhotoIDs []string `json:"photo_ids"`
	}](r)
	if err != nil {
		s.respondErr(w, err)
		return
	}
	// **والنصوصُ الحرّةُ تمرّ بالحارس** — انظر `text_limits.go`.
	if _, err := s.guardText(r.Context(),
		tf("request", &req.Request, maxCustomRequest, textguard.Notes),
		tf("address_text", &req.AddressText, maxAddressText, textguard.Address),
		tf("notes", &req.Notes, maxOrderNotes, textguard.Notes),
		tf("holder_name", &req.HolderName, maxPersonName, textguard.Name),
	); err != nil {
		s.respondErr(w, err)
		return
	}
	// **والصورةُ تغني عن النصّ** (٢٠٢٦-١١-١١): طلبٌ بلا نصٍّ وبصورةٍ يأخذ نصّاً ثابتاً.
	if strings.TrimSpace(req.Request) == "" && len(req.PhotoIDs) > 0 {
		req.Request = orders.CustomPhotoOnlyRequest
	}
	// **والأمانةُ بلا صاحبها ورقمه لا تُرسَل** (قرارُ المالك ٢٠٢٦-١٠-٣٠) — السائقُ يتّصل به.
	// **والرقمُ يُفحص كبقيّة الأرقام** ويُخزَّن دوليّاً.
	var holderPhone string
	// **والتطبيقُ القديمُ لا يرسلهما** — فيُقبل بلاهما (السائقُ يسأل بالدردشة كما كان)؛ **ومن أرسل
	// أحدَهما فليرسل الآخر.** والإلزامُ في التطبيق الجديد نفسِه.
	hasName, hasPhone := strings.TrimSpace(req.HolderName) != "", strings.TrimSpace(req.HolderPhone) != ""
	if req.Mode == orders.CustomModeAmanah && (hasName || hasPhone) {
		if !hasName || !hasPhone {
			s.respondErr(w, errAmanahHolder)
			return
		}
		p, ok := identity.NormalizePhone(req.HolderPhone)
		if !ok {
			s.respondErr(w, identity.ErrInvalidPhone)
			return
		}
		holderPhone = p
	}
	// **العملُ وعلامةُ تثبيتِ منع التكرار في معاملةٍ واحدة** — `XG-33`.
	s.WithIdempotentTx(w, r, func(ctx context.Context, q dbtx.Querier) (IdempotentBody, error) {
		o, after, err := s.orders.CreateCustomTx(ctx, q, userIDFrom(r), req.Request,
			req.AddressText, req.Payment, req.Notes, req.Lat, req.Lng)
		if err != nil {
			return IdempotentBody{}, err
		}
		// **وصورُه تُربط في المعاملة نفسِها** — فلا طلبَ بصورةٍ غريبة.
		if err := s.orders.AttachCustomPhotosTx(ctx, q, o.ID, userIDFrom(r), req.PhotoIDs); err != nil {
			return IdempotentBody{}, err
		}
		if len(req.PhotoIDs) > 0 {
			urls, err := s.orders.CustomPhotoURLsTx(ctx, q, o.ID)
			if err != nil {
				return IdempotentBody{}, err
			}
			o.CustomPhotos = urls
		}
		// **والأمانةُ تُكتب في معاملة الإنشاء نفسِها** — فلا يراها سائقٌ مشترياتٍ لحظة.
		if req.Mode == orders.CustomModeAmanah {
			if _, err := q.Exec(ctx, `UPDATE orders SET custom_mode = $2 WHERE id = $1`,
				o.ID, orders.CustomModeAmanah); err != nil {
				return IdempotentBody{}, err
			}
			// **وأجرتُها أجرتُها** (٢٠٢٦-١٠-١٣) — تُلقَط بدل أجرة المشتريات إن ضُبطت.
			// **إلّا أجرةَ المنطقة** (٢٠٢٦-١٢-٠٦) — تسبقها، و«أبعت» تُعاد بنقطة المستلِم تحت.
			if fee := s.orders.AmanahFeeSnapshot(ctx, q); fee != nil && !o.ZoneFeeApplied {
				if _, err := q.Exec(ctx, `UPDATE orders SET custom_fee_snapshot = $2
					WHERE id = $1 AND custom_fee_source = 'admin_defined'`, o.ID, *fee); err != nil {
					return IdempotentBody{}, err
				}
				o.CustomFeeSnapshot = fee
			}
			o.CustomMode = orders.CustomModeAmanah
			holderName := strings.TrimSpace(req.HolderName)
			if _, err := q.Exec(ctx, `UPDATE orders SET amanah_holder_name = $2, amanah_holder_phone = $3
				WHERE id = $1`, o.ID, holderName, holderPhone); err != nil {
				return IdempotentBody{}, err
			}
			o.HolderName, o.HolderPhone = holderName, holderPhone
			// **«بدّي أبعت أمانة»** (قرارُ المالك ٢٠٢٦-١١-١٩) — الاستلامُ من عنوانه، والتسليمُ لموقع المستلِم.
			if req.AmanahDirection == orders.AmanahSend {
				var rLat, rLng *float64
				if req.LocationRequestID != "" {
					lat, lng, err := linkAmanahLocationTx(ctx, q, req.LocationRequestID, userIDFrom(r), o.ID)
					if err != nil {
						return IdempotentBody{}, err
					}
					rLat, rLng = lat, lng
				}
				known, err := s.orders.SetAmanahSendTx(ctx, q, o.ID, rLat, rLng)
				if err != nil {
					return IdempotentBody{}, err
				}
				// **وأجرةُ المنطقة من نقطة المستلِم** — وبلاها أجرةُ اليوم (قرارُ المالك ٢٠٢٦-١٢-٠٦).
				var zLat, zLng *float64
				if known {
					zLat, zLng = rLat, rLng
				}
				if err := s.orders.AmanahSendZoneFeeTx(ctx, q, o, zLat, zLng); err != nil {
					return IdempotentBody{}, err
				}
				sLat, sLng := req.Lat, req.Lng
				o.AmanahDirection = orders.AmanahSend
				o.AmanahPickupLat, o.AmanahPickupLng = &sLat, &sLng
				o.PickupNote = orders.AmanahSenderNote
				o.DropoffKnown = known
				if known {
					o.Lat, o.Lng = *rLat, *rLng
				}
				req.PickupLat, req.PickupLng, req.LocationRequestID = nil, nil, ""
			} else {
				o.AmanahDirection = orders.AmanahReceive
			}
			// **وموقعُه إن طلبه منه** — وصل قبل الإرسال؟ نقطةُ استلامٍ الآن. وإلّا كُتب حين يصل.
			shared := false
			if req.LocationRequestID != "" && o.AmanahDirection == orders.AmanahReceive {
				lat, lng, err := linkAmanahLocationTx(ctx, q, req.LocationRequestID, userIDFrom(r), o.ID)
				if err != nil {
					return IdempotentBody{}, err
				}
				if lat != nil && lng != nil && req.PickupLat == nil {
					req.PickupLat, req.PickupLng, shared = lat, lng, true
				}
			}
			if req.PickupLat != nil && req.PickupLng != nil && o.AmanahDirection == orders.AmanahReceive {
				if err := s.orders.SetAmanahPickupTx(ctx, q, o.ID, *req.PickupLat, *req.PickupLng); err != nil {
					// **وموقعٌ شاركه صاحبُها خارجَ التغطية لا يُسقط الطلب** — السائقُ يتّصل به.
					if !shared {
						return IdempotentBody{}, err
					}
					s.logger.Warn("موقعُ الأمانة المُشارَك لم يُقبل نقطةَ استلام", "order", o.ID, "error", err)
					req.PickupLat, req.PickupLng = nil, nil
				}
			}
			if req.PickupLat != nil && req.PickupLng != nil {
				lat, lng := *req.PickupLat, *req.PickupLng
				o.AmanahPickupLat, o.AmanahPickupLng = &lat, &lng
				o.PickupNote = orders.AmanahPickupNote
			}
		}
		// **وردُّ الخاصّ يُشكَّل كالعاديّ** — **ولا بابَ يُعفى.**
		view, err := orderView(orders.AudienceCustomer, o)
		if err != nil {
			return IdempotentBody{}, err
		}
		return IdempotentBody{Status: http.StatusCreated, Payload: view, AfterCommit: func() {
			// **والبثُّ بعد التثبيت** — بابٌ واحدٌ يبلغ الأطرافَ كلَّها:
			// **العملياتِ التي تنتظر موافقتَها، وصاحبَ الطلب** —
			// **وكان يبلغ المكتبَ وحدَه** (`D22`).
			//
			// **وطلبٌ ينتظر من لا يعلم أنّه ينتظره لا يُخدَم** —
			// **وصاحبُه ينظر إلى شاشةٍ لا تتحرّك.**
			after()
			// **والطرفُ الآخر بالأمانة يوصله إشعارٌ بالتطبيق إن كان له حساب** (قرارُ المالك ٢٠٢٦-١١-٢٨).
			if o.CustomMode == orders.CustomModeAmanah {
				s.partyInvite(context.WithoutCancel(r.Context()), o.ID)
			}
		}}, nil
	})
}

// handleAgreeCustom **السائقُ يوثّق ما اتّفق عليه مع الزبون.**
//
// **بعد المحادثة لا قبلها**: يقول له الثمنَ فيوافق، ويقول له الأجرةَ فيوافق،
// **ثمّ يُوثَّق.** (قرارُ المالك.)
func (s *Server) handleAgreeCustom(w http.ResponseWriter, r *http.Request) {
	req, err := decode[struct {
		// Goods **رقمٌ عشريٌّ للدولار** (قرارُ المالك ٢٠٢٦-١١-٠٩) — وصحيحٌ لليرة كما كان.
		Goods float64 `json:"goods_amount"`
		Fee   int64   `json:"fee"`
		// Step **خطوةُ التوثيق** (٢٠٢٦-١٠-٠٣): `fee` ثمّ `goods` — وفارغٌ الاثنان معاً.
		Step string `json:"step"`
		// GoodsCurrency **عملةُ ثمن البضاعة** — `SYP` أو `USD`، **وغيابُه ليرةٌ** (التطبيقُ القديم).
		GoodsCurrency string `json:"goods_currency"`
	}](r)
	if err != nil {
		s.respondErr(w, err)
		return
	}
	goods, usd, ok := goodsUnits(req.Goods, req.GoodsCurrency, req.Step == orders.AgreeStepFee)
	if !ok {
		s.respondErr(w, errValidation)
		return
	}
	orderID := chi.URLParam(r, "id")
	if err := s.orders.AgreeCustomStepUSD(r.Context(), orderID, userIDFrom(r),
		req.Step, goods, req.Fee, usd); err != nil {
		s.respondErr(w, err)
		return
	}

	// **ويصل الزبونَ ما وُثّق باسمه.**
	//
	// **واتّفاقٌ لا يراه صاحبُه ليس اتّفاقاً**: قيل له في المحادثة، **ويبقى
	// مكتوباً حيث يراه** — فمن نسي رجع إليه، ومن خولف احتجّ به.
	var customerID string
	if err := s.pg.QueryRow(r.Context(),
		`SELECT customer_id::text FROM orders WHERE id = $1`, orderID).
		Scan(&customerID); err == nil {
		s.notify.Notify(r.Context(), notifications.Input{
			UserID: customerID, Kind: notifications.KindOrder,
			Title: notifTitles.customAgreed, Body: "",
			Entity: "order", EntityID: orderID, Href: "/portal/orders",
		})
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"agreed": true})
}

// handleDriverPriceRequest **الكابتن يطلب تعديل ثمن البضاعة بعد الاستلام** — والزبون يوافق
// أو يرفض (قرار المالك ٢٠٢٦-١١-٠٦، `orders/driver_price_request.go`). **والسبب إلزامي.**
func (s *Server) handleDriverPriceRequest(w http.ResponseWriter, r *http.Request) {
	req, err := decode[struct {
		Goods  float64 `json:"goods_amount"`
		Reason string  `json:"reason"`
		// GoodsCurrency **عملةُ الثمن** (٢٠٢٦-١١-٠٩) — عملةُ الثمن المؤكَّد نفسُها، وغيابُه ليرة.
		GoodsCurrency string `json:"goods_currency"`
	}](r)
	if err != nil {
		s.respondErr(w, err)
		return
	}
	units, ok := orders.AmountUnits(req.Goods, req.GoodsCurrency)
	if !ok {
		s.respondErr(w, errValidation)
		return
	}
	o, err := s.orders.RequestDriverPriceCurrency(r.Context(), chi.URLParam(r, "id"), userIDFrom(r),
		units, req.GoodsCurrency, req.Reason)
	if err != nil {
		s.respondErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{
		"requested": true, "total": o.Total, "quote_version": o.QuoteVersion,
	})
}

// handleConfirmQuote **الزبونُ يؤكّد العرضَ ويختار طريقةَ الدفع** — Batch 2a.
//
// (قرارُ المالك: العرضُ يُقفَل بتأكيدٍ من الزبون قبل أن يبدأ الشراء.)
//
// **ويُرسِل الزبونُ ما رآه** — المبلغَ والنسخة — **فإن تبدّل العرضُ بينهما رُدّ
// `quote_changed`** ليقرأ الجديدَ ويؤكّده. **والمحفظةُ لا تُقبَل إلّا إن غطّى
// المتاحُ المبلغَ، ويُحجَز فوراً.**
func (s *Server) handleConfirmQuote(w http.ResponseWriter, r *http.Request) {
	req, err := decode[struct {
		// Payment **نقدٌ أو محفظة** — يُختار عند القفل لا عند الطلب.
		Payment string `json:"payment_method"`
		// WalletScope **«الكل من المحفظة» (`full`) أو «التوصيل من المحفظة والباقي كاش»
		// (`delivery`)** — قرارُ المالك ٢٠٢٦-١١-٠٩. **وغيابُه مع `wallet` يعني `full`.**
		WalletScope string `json:"wallet_scope"`
		// ExpectedTotal وExpectedQuoteVersion **العرضُ الذي رآه الزبونُ** —
		// يُطابَقان بالحاليّ، وإلّا فتغيّر السعرُ تحت يده.
		ExpectedTotal        int64 `json:"expected_total"`
		ExpectedQuoteVersion int64 `json:"expected_quote_version"`
		// Tip **إكراميةُ الكابتن** (قرارُ المالك ٢٠٢٦-١١-٢٥) — غيابُها = ما تغيّرت.
		Tip *int64 `json:"tip"`
	}](r)
	if err != nil {
		s.respondErr(w, err)
		return
	}
	orderID := chi.URLParam(r, "id")
	o, err := s.orders.ConfirmQuoteScopeTip(r.Context(), orderID, userIDFrom(r),
		req.Payment, req.WalletScope, req.Tip, req.ExpectedTotal, req.ExpectedQuoteVersion)
	if err != nil {
		s.respondErr(w, err)
		return
	}
	view, err := orderView(orders.AudienceCustomer, o)
	if err != nil {
		s.respondErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, view)
}

// handleChangeWalletScope **الزبونُ يبدّل شو بيندفع من المحفظة** (قرارُ المالك ٢٠٢٦-١١-٠٩).
//
// الطلبُ العاديُّ والخاصُّ المؤكَّد — **حتّى يوصل الكابتن للباب** (`at_dropoff`). **ويرسل
// المجموعَ الذي رآه** (`expected_total`) — فإن تغيّر رُدّ `order_changed`. **ومحميٌّ من
// الإعادة** (`Idempotency-Key`) كأبواب المال، **ونفسُ الاختيار ثانيةً لا شيء.**
func (s *Server) handleChangeWalletScope(w http.ResponseWriter, r *http.Request) {
	req, err := decode[struct {
		// WalletScope **none | full | delivery**.
		WalletScope   string `json:"wallet_scope"`
		ExpectedTotal int64  `json:"expected_total"`
		// PayShamcash **«شام كاش عند الاستلام»** (٢٠٢٦-١١-٢٥) — غيابُه = متل ما هو.
		PayShamcash *bool `json:"pay_shamcash"`
		// Tip **إكراميةُ الكابتن** (قرارُ المالك ٢٠٢٦-١١-٢٥) — غيابُها = ما تغيّرت، والكاش بيفكّها.
		Tip *int64 `json:"tip"`
	}](r)
	if err != nil {
		s.respondErr(w, err)
		return
	}
	// **السقفُ قبل المعاملة** (`XG-46`)، **والمالُ وعلامةُ منع التكرار في معاملةٍ واحدة** (`XG-33`).
	limit := s.orders.DriverCashLimit(r.Context())
	s.WithIdempotentTx(w, r, func(ctx context.Context, q dbtx.Querier) (IdempotentBody, error) {
		o, after, err := s.orders.ChangeWalletScopeTx(ctx, q, chi.URLParam(r, "id"), userIDFrom(r),
			req.WalletScope, req.PayShamcash, req.ExpectedTotal, limit, req.Tip)
		if err != nil {
			return IdempotentBody{}, err
		}
		view, err := orderView(orders.AudienceCustomer, o)
		if err != nil {
			return IdempotentBody{}, err
		}
		return IdempotentBody{Status: http.StatusOK, Payload: view, AfterCommit: after}, nil
	})
}

// handleRejectQuote **الزبونُ يرفض السعرَ الجديد** (قرارُ المالك ٢٠٢٦-١٠-١٥).
//
// **لا جسمَ له** — الطلبُ يبقى حيث هو، وتُكتب علامةٌ يراها المكتب.
func (s *Server) handleRejectQuote(w http.ResponseWriter, r *http.Request) {
	o, err := s.orders.RejectQuote(r.Context(), chi.URLParam(r, "id"), userIDFrom(r))
	if err != nil {
		s.respondErr(w, err)
		return
	}
	view, err := orderView(orders.AudienceCustomer, o)
	if err != nil {
		s.respondErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, view)
}

// handleAdminOverrideCustomQuote **الأدمنُ يعدّل عرضَ الطلب المخصَّص** — Batch 2a.
//
// (قرارُ المالك ٢٠٢٦-١٠-١٥: صعوداً ونزولاً حتّى التسليم، موثَّقاً بسبب — والزيادةُ
// بعد الاستلام تنتظر تأكيدَ الزبون. انظر `AdminOverrideCustomQuote`.)
//
// **والسببُ إلزاميّ**: تدخّلٌ ماليٌّ بتقدير إنسان، **وبلا كلمةٍ لا يُراجَع.**
// **والتوثيقُ في المحرّك** (`audit_log` داخلَ المعاملة) — لا في المعالِج.
func (s *Server) handleAdminOverrideCustomQuote(w http.ResponseWriter, r *http.Request) {
	req, err := decode[struct {
		// Goods **رقمٌ عشريٌّ للدولار** (٢٠٢٦-١١-٠٩).
		Goods  float64 `json:"goods_amount"`
		Fee    int64   `json:"fee"`
		Reason string  `json:"reason"`
		// GoodsCurrency **عملةُ الثمن** — `SYP` أو `USD`، وغيابُه ليرة.
		GoodsCurrency string `json:"goods_currency"`
	}](r)
	if err != nil {
		s.respondErr(w, err)
		return
	}
	goods, usd, ok := goodsUnits(req.Goods, req.GoodsCurrency, false)
	if !ok || req.Fee < 0 || len(req.Reason) == 0 {
		s.respondErr(w, errValidation)
		return
	}
	orderID := chi.URLParam(r, "id")
	o, err := s.orders.AdminOverrideCustomQuoteUSD(r.Context(), orderID, userIDFrom(r),
		goods, req.Fee, usd, req.Reason)
	if err != nil {
		s.respondErr(w, err)
		return
	}
	view, err := orderView(orders.AudienceOps, o)
	if err != nil {
		s.respondErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, view)
}

// goodsUnits **ثمنُ البضاعة كما يُحفظ بعملته** (قرارُ المالك ٢٠٢٦-١١-٠٩) — الليرةُ صحيحةٌ في `goods`،
// **والدولارُ بالسنتات في `usd`** و`goods` صفر. **وغيابُ العملة ليرةٌ** (التطبيقُ القديم).
// `feeStep`: خطوةُ الأجرة لا ثمنَ فيها — يُهمَل ما أُرسل. **ودولارٌ صفرٌ أو سالبٌ يُردّ.**
func goodsUnits(v float64, currency string, feeStep bool) (int64, *int64, bool) {
	if feeStep {
		return 0, nil, true
	}
	units, ok := orders.AmountUnits(v, currency)
	if !ok || units < 0 {
		return 0, nil, false
	}
	if currency == orders.CurrencyUSD {
		if units <= 0 {
			return 0, nil, false
		}
		return 0, &units, true
	}
	return units, nil, true
}
