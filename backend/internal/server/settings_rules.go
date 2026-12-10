package server

// قواعدُ حفظ الإعدادات — قراراتُ المالك ٢٠٢٦-١٠-٠٤ (الإعدادات).

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"

	"github.com/servacode/rahalgo/backend/internal/httpx"
	"github.com/servacode/rahalgo/backend/internal/orders"
	"github.com/servacode/rahalgo/backend/internal/settings"
)

// settingConflictErr **قيمةٌ تتعارض مع مفتاحٍ مرتبط** — ويُسمّى الطرفُ الآخر
// كي تقول اللوحةُ أيَّ بطاقةٍ تُراجَع.
func settingConflictErr(with string) *httpx.AppError {
	e := httpx.NewError(http.StatusBadRequest, "setting_conflict", "errors.setting_conflict")
	e.Details = map[string]any{"with": with}
	return e
}

// errPlatformShareOverMax **حصّةُ المنصّة بالنسبة فوق ٩٠٪** (قرارُ المالك ٢٠٢٦-١٠-٢٧).
//
// **كانت تُحفظ ثمّ تُقصّ صامتةً عند الحساب** (`platformShare`) — فيقرأ المالكُ «٩٥» في
// الشاشة ويأخذ التطبيقُ تسعين. **فصار البابُ يردّها برسالةٍ تقول السبب**: لا بدّ أن يبقى
// للسائق شيء، ومن أراد أكثرَ فطريقتُه «مبلغ ثابت».
var errPlatformShareOverMax = httpx.NewError(http.StatusBadRequest,
	"platform_share_over_max", "errors.platform_share_over_max")

// checkPlatformShare **النسبةُ لا تتجاوز ٩٠** — في الحالين: رقمٌ جديدٌ والطريقةُ «نسبة»،
// أو طريقةٌ تصير «نسبة» والرقمُ المحفوظُ فوق التسعين. **و`norm` القيمةُ بعد `Validate`.**
func (s *Server) checkPlatformShare(ctx context.Context, key string, norm any) error {
	for _, kind := range orders.ShareValueKinds {
		valueKey := orders.SettingShare(kind)
		modeKey := valueKey + "_mode"
		switch key {
		case valueKey:
			n, ok := norm.(int64)
			if ok && n > orders.PlatformSharePercentMax && s.settings.GetString(ctx, modeKey) != "fixed" {
				return errPlatformShareOverMax
			}
		case modeKey:
			mode, _ := norm.(string)
			if mode != "fixed" && s.settings.GetInt(ctx, valueKey) > orders.PlatformSharePercentMax {
				return errPlatformShareOverMax
			}
		}
	}
	return nil
}

// settingPlaceholderErr **قالبٌ ينقصه نصٌّ إلزاميّ** — `{code}` في قالب الرمز.
func settingPlaceholderErr(placeholder string) *httpx.AppError {
	e := httpx.NewError(http.StatusBadRequest, "setting_placeholder_missing",
		"errors.setting_placeholder_missing")
	e.Details = map[string]any{"placeholder": placeholder}
	return e
}

// currentSettingValue **القيمةُ النافذةُ الآن** — المحفوظةُ أو الافتراض.
//
// **والمفتاحُ غيرُ المحفوظ يُقارَن بافتراضه** — فمن «حفظ» الافتراضَ نفسَه لم
// يغيّر شيئاً أيضاً.
func (s *Server) currentSettingValue(ctx context.Context, key string) (any, bool) {
	raw, err := s.settings.GetRaw(ctx, key)
	if err != nil || len(raw) == 0 {
		d, ok := settings.Lookup(key)
		if !ok {
			return nil, false
		}
		raw, err = json.Marshal(d.Default)
		if err != nil {
			return nil, false
		}
	}
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return nil, false
	}
	return v, true
}

// sameSettingValue **أهما القيمةُ نفسُها؟** — `10` و`10.0` سواء.
func sameSettingValue(cur, next any) bool {
	if n, ok := next.(int64); ok {
		f, ok := cur.(float64)
		return ok && f == float64(n)
	}
	return reflect.DeepEqual(cur, next)
}
