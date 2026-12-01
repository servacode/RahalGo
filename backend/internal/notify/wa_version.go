package notify

// ══════════════════════════════════════════════════════════════════════
// **نسخةُ واتساب تتحدّث لحالها** — قرارُ المالك ٢٠٢٦-١٢-٠١
// ══════════════════════════════════════════════════════════════════════
//
// «whatsapp pairing ended: err-client-outdated» — واتساب رفض رقمَ النسخة المكتوب بالمكتبة لأنها قديمة.
// «لازم تحديث المكتبات يكون تلقائي مشان مانوقع بنفس هي المشكلة مرة ثانية». **فقبل كل اتصال** منسأل
// واتساب ويب عن نسختو الحالية (مرّة كل `waVersionEvery` بالأكثر) ومنكتبها للمكتبة؛ وإذا فشل السؤال
// منضل على آخر نسخة معروفة — ما بيوقف شي.

import (
	"context"
	"net/http"
	"sync"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/store"
)

// waVersionEvery **كل قدّيش منعيد السؤال.**
const waVersionEvery = 6 * time.Hour

var waVersionState struct {
	sync.Mutex
	checked time.Time
}

// refreshWAVersion **يحدّث رقمَ نسخة واتساب من المصدر** — ويرجع بلا خطأ دايماً.
func (s *WhatsAppSender) refreshWAVersion(ctx context.Context) {
	waVersionState.Lock()
	if !waVersionState.checked.IsZero() && time.Since(waVersionState.checked) < waVersionEvery {
		waVersionState.Unlock()
		return
	}
	waVersionState.checked = time.Now()
	waVersionState.Unlock()

	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	latest, err := whatsmeow.GetLatestVersion(ctx, &http.Client{Timeout: 15 * time.Second})
	if err != nil || latest == nil {
		if s.logger != nil {
			s.logger.Warn("whatsapp: latest version lookup failed", "error", err)
		}
		return
	}
	current := store.GetWAVersion()
	if latest.LessThan(current) || *latest == current {
		return
	}
	store.SetWAVersion(*latest)
	if s.logger != nil {
		s.logger.Info("whatsapp: client version updated", "from", current.String(), "to", latest.String())
	}
}
