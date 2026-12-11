package orders

/*
**الحديثُ يبدأ بنفسه لحظةَ يأخذ السائقُ الطلبَ الخاصّ.**

(قرارُ المالك ٢٠٢٦-٠٨-١٠: «مجرّد ما السائق ياخذ الطلب يجب أن تُفتح دردشة عند
 الطرفين، ورسالةٌ تلقائيّةٌ للسائق بالطلب المطلوب، وردٌّ للمستخدم: لقد استلمتُ
 طلبك سوف تصلك تفاصيل السعر بعد قليل».)

# ولماذا لا تكفي قناةٌ مفتوحةٌ فارغة

**القناةُ كانت تُفتح ولا يقول فيها أحدٌ شيئاً.** والفقّاعةُ لا تظهر إلّا بحديثٍ
يُنبّه، **فيبقى الطرفان ينتظر كلٌّ منهما الآخر**: السائقُ لا يعرف أنّ عليه أن
يبدأ، والزبونُ لا يعرف أنّ أحداً أخذ طلبَه.

**والطلبُ الخاصُّ لا يمشي بلا كلام**: لا سعرَ فيه ولا أجرةَ حتّى يتّفقا. **فصمتُ
الدقائق الأولى هو العطبُ نفسُه** — لا واجهةٌ ناقصة.

# ورسالتان لا واحدة

**الأولى نصُّ الطلب كما كتبه صاحبُه** — تُنسَب إليه لأنّها كلامُه حرفاً بحرف.
**وبها يفتح السائقُ الحديثَ وهو يعرف ما المطلوب**، لا «افتح واسأل».

**والثانية جوابٌ باسم السائق**: «استلمتُ طلبك». **وهي واقعٌ لا وعد** — أخذ
الطلبَ فعلاً، وهذا ما تقوله. **والزبونُ ينتظر خبراً** ولو بعد دقيقة.

# وتُكتب مرّةً لا مرّتين

**الإسنادُ يقع أكثرَ من مرّة**: يُسحب الطلبُ من سائقٍ فيُعاد إلى الطابور فيأخذه
ثانٍ. **فنصُّ الطلب يُكتب إن كان الحديثُ فارغاً**، **وتحيّةُ السائق تُكتب لمن
لم يقل في هذا الحديث شيئاً بعد** — فالسائقُ الثاني يُحيّي والنصُّ لا يُكرَّر.

# وبعد الإيداع لا داخلَه

**رسالةٌ تعذّرت كتابتُها لا تُبطل إسناداً وقع** — الطلبُ في يد السائق فعلاً،
**ومعاملةٌ تسقط لأجل سطرِ حديثٍ تترك الطلبَ بلا صاحب.**
*/

import (
	"context"
	"fmt"

	"github.com/servacode/rahalgo/backend/internal/textguard"
)

// customGreeting **جوابُ السائق الأوّل — باسمه لأنّه واقعُه.**
const customGreeting = "استلمتُ طلبك — سوف تصلك تفاصيل السعر وأجرة التوصيل بعد قليل."

// **وحين تفرض المنصّةُ الأجرة لا «تفاصيلَ تصلك»** (قرارُ المالك ٢٠٢٦-١٠-١٢: «بما ان
// السعر موثق من المنصة المفروض استلمت طلبك وانا في طريقي لاستلام امانتك») — **الأجرةُ
// يعرفها من لحظة الطلب، ولا شيءَ ينتظره.**
const (
	fixedGreetingAmanah   = "استلمتُ طلبك — في طريقي لاستلام أمانتك."
	fixedGreetingPurchase = "استلمتُ طلبك — في طريقي لشراء طلبك."
)

// plainGreeting **وأوّلُ كلمةٍ في طلبٍ عاديّ.**
//
// ══════════════════════════════════════════════════════════════════════
// **والحديثُ يُفتح في العاديّ كما في الخاصّ**
// ══════════════════════════════════════════════════════════════════════
//
// (قرارُ المالك ٢٠٢٦-٠٨-١١: «هل نسمح للدردشة أيضاً إذا كان الطلبُ عاديّاً
//
//	ولیس خاصّاً — تفتح دردشةٌ عند الطرفين فيعلم الزبونُ بحال طلبه».)
//
// **والقناةُ كانت مفتوحةً أصلاً بعد تعيين السائق** — لكنّها صامتة. **وقناةٌ
// فارغةٌ لا يعرف أحدٌ أنّها موجودة**: الزبونُ لا يرى فقّاعةً تدعوه، والسائقُ
// لا يعلم أنّ له باباً إلى صاحب الطلب.
//
// **فيقع ما تقع فيه كلُّ منصّة**: يتأخّر السائقُ أو يضلّ العنوانَ، **فيتّصل
// الزبونُ بالمنصّة أو يُلغي** — والحلُّ كان في يده ولم يُعرَض عليه.
//
// **ولا نصَّ طلبٍ هنا يُنقل**: الطلبُ العاديُّ أصنافٌ يراها الطرفان في
// الكرت، **ونسخُها في الحديث تكرارٌ يزاحم ما يُكتب بعده.** فسطرٌ واحدٌ
// يفتح الباب.
const plainGreeting = "أنا سائقُ طلبك — تواصل معي هنا إن احتجتَ شيئاً."

// openCustomChat **يكتب أوّلَ سطرين في حديث الطلب الخاصّ.**
//
// **ولا يردّ خطأً يوقف شيئاً** — يُسجَّل ويمضي.
func (s *Service) openCustomChat(ctx context.Context, orderID, customerID, driverID string) {
	if driverID == "" {
		return
	}

	// **نصُّ الطلب من الصفّ لا من الذاكرة** — قد يكون عُدّل بعد الإنشاء.
	var request, source, mode string
	// **وإذنُ الكابتن بتعديل الأجرة لا يُقرأ** — أُلغي (قرارُ المالك ٢٠٢٦-١٢-١١): أجرةُ المنصّة مفروضة.
	if err := s.db.QueryRow(ctx,
		`SELECT COALESCE(custom_request, ''), custom_fee_source, custom_mode
		 FROM orders WHERE id = $1`,
		orderID).Scan(&request, &source, &mode); err != nil {
		s.logger.Error("الطلب الخاصّ: تعذّرت قراءةُ نصّ الطلب", "order", orderID, "error", err)
		return
	}
	if request == "" {
		return
	}

	// **الأولى: كلامُ الزبون — إن كان الحديثُ فارغاً.**
	//
	// **والشرطُ في الاستعلام لا في نداءين** — بين السؤال والكتابة تقع كتابةٌ
	// أخرى، **فيُكتب النصُّ مرّتين** لسائقين أخذا الطلبَ في ثانيةٍ واحدة.
	//
	// **وفراغُ حديث هذا السائق لا حديثِ الطلب** (قرارُ المالك ٢٠٢٦-١٠-٠٢:
	// حديثٌ جديدٌ لكلّ سائق) — **فالثاني يقرأ ما طُلب كما قرأه الأوّل.**
	//
	// **ورقمُ الزبون في نصّ طلبه يُخفى «***»** (قرارُ المالك ٢٠٢٦-١١-٠٥) — كان يمرّ
	// إلى السائق بلا حارس. **ويُوسَم السطرُ كحديثٍ مُخفى** والأصلُ في `flag_word`
	// للإدارة؛ **ولا تنبيهَ هنا**: كلامُ الزبون في طلبه، والوسمُ يكفي.
	request, hits := textguard.MaskContacts(request, "***")
	summary := textguard.ContactSummary(hits)
	if _, err := s.db.Exec(ctx, `
		INSERT INTO order_messages (order_id, sender_id, sender_role, body, driver_id, auto,
		                            flagged, contact_leak, flag_word)
		SELECT $1, $2, 'customer', $3, $4, true, $5, $5, NULLIF($6, '')
		WHERE NOT EXISTS (SELECT 1 FROM order_messages
		                  WHERE order_id = $1 AND driver_id = $4)`,
		orderID, customerID, request, driverID, len(hits) > 0, summary); err != nil {
		s.logger.Error("الطلب الخاصّ: تعذّرت كتابةُ نصّ الطلب في الحديث",
			"order", orderID, "error", err)
	}

	// **والثانية: جوابُ هذا السائق — إن لم يكن قال شيئاً بعد.**
	if _, err := s.db.Exec(ctx, `
		INSERT INTO order_messages (order_id, sender_id, sender_role, body, driver_id, auto)
		SELECT $1, $2, 'driver', $3, $2, true
		WHERE NOT EXISTS (SELECT 1 FROM order_messages
		                  WHERE order_id = $1 AND sender_id = $2)`,
		orderID, driverID, greetingFor(source, false, mode)); err != nil {
		s.logger.Error("الطلب الخاصّ: تعذّرت كتابةُ جواب السائق",
			"order", orderID, "error", err)
	}
}

// greetingFor **تحيّةُ السائق بحسب من يملك الأجرة.**
func greetingFor(source string, mayChange bool, mode string) string {
	if source != "admin_defined" || mayChange {
		return customGreeting
	}
	if mode == CustomModeAmanah {
		return fixedGreetingAmanah
	}
	return fixedGreetingPurchase
}

// openPlainChat **يفتح حديثَ الطلب العاديّ بسطرٍ من سائقه.**
//
// **والشرطُ في الاستعلام لا في نداءين** — كما في الخاصّ: بين السؤال والكتابة
// تقع كتابةٌ أخرى، **فيُكتب السطرُ مرّتين** لسائقين أخذا الطلبَ في ثانية.
func (s *Service) openPlainChat(ctx context.Context, orderID, driverID string) {
	if driverID == "" {
		return
	}
	if _, err := s.db.Exec(ctx, `
		INSERT INTO order_messages (order_id, sender_id, sender_role, body, driver_id, auto)
		SELECT $1, $2, 'driver', $3, $2, true
		WHERE NOT EXISTS (SELECT 1 FROM order_messages
		                  WHERE order_id = $1 AND sender_id = $2)`,
		orderID, driverID, plainGreeting); err != nil {
		s.logger.Error("تعذّر فتحُ حديث الطلب", "order", orderID, "error", err)
	}
}

// ══════════════════════════════════════════════════════════════════════
// **وسطرٌ في الحديث عند كلّ خطوة**
// ══════════════════════════════════════════════════════════════════════
//
// (البندُ الثاني عشر في قائمة المالك ٢٠٢٦-٠٨-١٢: «رسائل تلقائية للزبون
//
//	بكلّ خطوة: في طريقي للمتجر · استلمت طلبك · وصلتك».)
//
// # لماذا في الحديث لا في الإشعار وحدَه
//
// **الإشعارُ يمرّ ويُمحى** — والزبونُ الذي فتح تطبيقَه بعد ربع ساعةٍ لا
// يجد شيئاً. **والحديثُ يبقى**: يقرأ فيه أين صار طلبُه بلا أن يسأل.
//
// **وهي باسم السائق** لأنّها فعلُه — **لا إشعارَ نظامٍ بلا وجه.**
//
// # ولا سطرَ لكلّ حال
//
// **`at_pickup` ليست خبراً للزبون**: وقوفُ السائق عند المتجر شأنُ
// السائق. **وأربعةٌ تكفي**: مشى · استلم · وصل · سلّم. **ومن كتب سطراً
// لكلّ انتقالٍ** حوّل الحديثَ إلى سجلٍّ لا يُقرأ.
// agreeLine **سطرُ التوثيق في الحديث** — بمبلغه.
func agreeLine(step, mode string, goods, fee int64, usd *int64) string {
	// **ثمنٌ بالدولار يُقال بعملته ولا يُجمع مع الأجرة** (قرارُ المالك ٢٠٢٦-١١-٠٩).
	if usd != nil && step != AgreeStepFee && mode != CustomModeAmanah {
		return fmt.Sprintf("ثمن البضاعة: %s\nأجرة التوصيل: %s ل.س — بانتظار موافقتك.",
			AmountText(*usd, CurrencyUSD), groupDigits(fee))
	}
	switch {
	case step == AgreeStepGoods:
		// **ثلاثةُ أسطرٍ لا جملةٌ يُحسب منها** (ملاحظةُ المالك ٢٠٢٦-١٠-١٢: «بالرسائل
		// لازم ينذكر أجرة التوصيل كمان») — كان «المجموع مع التوصيل» يترك الأجرةَ
		// يطرحها الزبونُ بنفسه.
		return fmt.Sprintf("ثمن البضاعة: %s ل.س\nأجرة التوصيل: %s ل.س\nالمجموع: %s ل.س — بانتظار موافقتك.",
			groupDigits(goods), groupDigits(fee), groupDigits(goods+fee))
	case step == AgreeStepFee || mode == CustomModeAmanah || goods == 0:
		return fmt.Sprintf("أجرة التوصيل: %s ل.س — بانتظار موافقتك.", groupDigits(fee))
	default:
		return fmt.Sprintf("ثمن البضاعة: %s ل.س · أجرة التوصيل: %s ل.س — المجموع %s ل.س. بانتظار موافقتك.",
			groupDigits(goods), groupDigits(fee), groupDigits(goods+fee))
	}
}

// quoteLine **سطرٌ تلقائيٌّ في حديث الطلب الخاصّ** — من السائق حين يوثّق، ومن الزبون حين يؤكّد.
func (s *Service) quoteLine(ctx context.Context, orderID, senderID, role, line string) {
	if senderID == "" || line == "" {
		return
	}
	var driverID *string
	if err := s.db.QueryRow(ctx, `SELECT driver_id::text FROM orders WHERE id = $1`, orderID).
		Scan(&driverID); err != nil || driverID == nil {
		return
	}
	// **ولا يتكرّر السطرُ نفسُه** (تجربةُ المالك ٢٠٢٦-١٠-٣٠: سطرُ السعر ظهر خمسَ مرّاتٍ في دقيقة) —
	// حفظُ السعر نفسِه مرّةً ثانية (ضغطٌ مكرّرٌ أو إعادةُ محاولة) لا يكتب سطراً ثانياً إن كان
	// آخرُ سطرٍ في الحديث هو هو.
	if _, err := s.db.Exec(ctx, `
		INSERT INTO order_messages (order_id, sender_id, sender_role, body, driver_id, auto)
		SELECT $1, $2, $3, $4, $5, true
		 WHERE COALESCE((SELECT body FROM order_messages WHERE order_id = $1
		                  ORDER BY created_at DESC, id DESC LIMIT 1), '') <> $4`,
		orderID, senderID, role, line, *driverID); err != nil {
		s.logger.Error("تعذّر كتبُ سطر التوثيق", "order", orderID, "error", err)
	}
}

var stepLines = map[string]string{
	StAssigned:  "استلمتُ طلبك — في طريقي إلى المتجر.",
	StPickedUp:  "استلمتُ طلبك من المتجر — في طريقي إليك.",
	StAtDropoff: "وصلتُ إليك.",
	StDelivered: "سُلّم الطلب — شكراً لك.",
}

// ══════════════════════════════════════════════════════════════════════
// **وسطورُ الطلب الخاصّ لا تذكر متجرا**
// ══════════════════════════════════════════════════════════════════════
//
// (شكوى المالك ٢٠٢٦-٠٨-١٣ على البطاقة، **وهذه العائلةُ نفسُها في
//
//	الحديث** — وأمسكها اختبارُ القاعدة.)
//
// **«في طريقي إلى المتجر» تصل زبونَ طلبٍ خاصٍّ ولا متجرَ فيه** —
// السائقُ يشتريه بنفسه من حيث وجده. **وخبرٌ كاذبٌ يصل الزبونَ في حديثه
// أسوأُ من صمت**: يسأل «أيّ متجر؟» فلا جواب.
//
// **والإسنادُ بلا سطرٍ هنا**: `openCustomChat` تكتب تحيّتَها لحظتَه
// («سوف تصلك تفاصيل السعر وأجرة التوصيل») — **وسطرٌ ثانٍ في اللحظة
// نفسِها يقول الشيءَ مرّتين.**
// amanahPickedLine **والأمانةُ تُستلم لا تُشترى** (قِيس في دورة المحاكي ٢٠٢٦-١٠-٠٣).
const amanahPickedLine = "استلمتُ الأمانة — في طريقي إليك."

var customStepLines = map[string]string{
	StPickedUp:  "اشتريتُ طلبك — في طريقي إليك.",
	StAtDropoff: "وصلتُ إليك.",
	StDelivered: "سُلّم الطلب — شكراً لك.",
}

// ══════════════════════════════════════════════════════════════════════
// **وسطورُ «لدي توصيلة» للمتجر** (قرارُ المالك ٢٠٢٦-١١-٢٧)
// ══════════════════════════════════════════════════════════════════════
//
// المتجرُ صار طرفَ الحديث (٢٠٢٦-١١-٢٦)، **فيعرف ما يجري في كلّ مرحلةٍ كما يعرف
// الزبون** — **وبلغةٍ رسميّةٍ لا عاميّة** («مافي شي اسمو جاي لعندك هلق، لازم في
// طريقي إليك»). **وفي «الإحضار» تنقلب الوقفتان**: الاستلامُ من عند المستلِم،
// والوجهةُ المتجرُ نفسُه — فيُقال له «إليك».
var storeSendLines = map[string]string{
	StAssigned:  "استلمتُ التوصيلة — في طريقي إلى المتجر.",
	StAtPickup:  "وصلتُ إلى المتجر.",
	StPickedUp:  "استلمتُ الغرض — في طريقي إلى المستلم.",
	StAtDropoff: "وصلتُ إلى المستلم.",
	StDelivered: "سُلّمت التوصيلة إلى المستلم.",
}

var storeFetchLines = map[string]string{
	StAssigned:  "استلمتُ طلب الإحضار — في طريقي إلى عنوان الاستلام.",
	StAtPickup:  "وصلتُ إلى عنوان الاستلام.",
	StPickedUp:  "استلمتُ الغرض — في طريقي إليك.",
	StAtDropoff: "وصلتُ إليك.",
	StDelivered: "سُلّم الغرض إليك.",
}

// storeStepLine **سطرُ المرحلة في حديث المتجر والكابتن** — مرّةً لكلّ كابتنٍ وخطوة،
// **ولا يُفشل الانتقال** كأخيه `stepLine`.
func (s *Service) storeStepLine(ctx context.Context, orderID, driverID, to string) {
	if driverID == "" {
		return
	}
	var mode string
	if err := s.db.QueryRow(ctx, `SELECT COALESCE(delivery_mode, '') FROM orders WHERE id = $1`, orderID).Scan(&mode); err != nil {
		return
	}
	table := storeSendLines
	if mode == DeliveryModeFetch {
		table = storeFetchLines
	}
	line, ok := table[to]
	if !ok {
		return
	}
	if _, err := s.db.Exec(ctx, `
		INSERT INTO order_messages (order_id, sender_id, sender_role, body, driver_id, auto)
		SELECT $1, $2, 'driver', $3, $2, true
		WHERE NOT EXISTS (SELECT 1 FROM order_messages
		                  WHERE order_id = $1 AND driver_id = $2 AND body = $3)`,
		orderID, driverID, line); err != nil {
		s.logger.Error("تعذّر كتبُ سطر خطوة التوصيلة", "order", orderID, "error", err)
	}
}

// stepLine يكتب سطرَ الخطوة في حديث الطلب — **مرّةً واحدةً لكلّ خطوة.**
//
// **ولا يُفشل الانتقال**: الطلبُ تحرّك فعلاً، **ومعاملةٌ تسقط لأجل سطرِ
// حديثٍ** تترك الطلبَ بين حالين.
func (s *Service) stepLine(ctx context.Context, orderID, driverID, kind, to string) {
	table := stepLines
	if kind == KindCustom {
		table = customStepLines
	}
	line, ok := table[to]
	if !ok || driverID == "" {
		return
	}
	if kind == KindCustom && to == StPickedUp {
		var mode string
		if err := s.db.QueryRow(ctx, `SELECT custom_mode FROM orders WHERE id = $1`, orderID).Scan(&mode); err == nil &&
			mode == CustomModeAmanah {
			line = amanahPickedLine
		}
	}
	// **ومرّةً في ولاية كلّ سائق** (قرارُ المالك ٢٠٢٦-١٠-٠٢) — كان الشرطُ
	// على الطلب كلِّه، **فالسائقُ الثاني يستلم ولا يقول «استلمتُ طلبك»**
	// لأنّ الأوّلَ قالها في حديثٍ لم يعد يُقرأ.
	if _, err := s.db.Exec(ctx, `
		INSERT INTO order_messages (order_id, sender_id, sender_role, body, driver_id, auto)
		SELECT $1, $2, 'driver', $3, $2, true
		WHERE NOT EXISTS (SELECT 1 FROM order_messages
		                  WHERE order_id = $1 AND driver_id = $2 AND body = $3)`,
		orderID, driverID, line); err != nil {
		s.logger.Error("تعذّر كتبُ سطر الخطوة", "order", orderID, "error", err)
	}
}
