package com.rahalgo.customer.orders

import android.app.Application
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.lifecycle.AndroidViewModel
import androidx.lifecycle.viewModelScope
import com.rahalgo.customer.R
import com.rahalgo.shared.customer.ComplaintReason
import com.rahalgo.shared.customer.CustomerApi
import com.rahalgo.shared.customer.MyOrder
import com.rahalgo.shared.net.ApiClient
import com.rahalgo.ui.AppCore
import com.rahalgo.ui.Attempt
import com.rahalgo.ui.Flash
import com.rahalgo.ui.Refresh
import com.rahalgo.ui.apiError
import kotlinx.coroutines.flow.drop
import kotlinx.coroutines.launch

// **مفتاحُ القائمةِ الدائمةِ لِما سُئل تلقائيّاً** (Batch 4) — في
// SharedPreferences، فلا يُعاد سؤالُ الطلبِ نفسِه بعد إعادةِ التشغيل.
private const val KEY_AUTO_PROMPTED = "auto_prompted"

/** **نافذةُ السؤال التلقائيّ عن التقييم** — ما سُلّم قبلها لا يُسأل عنه تلقائيّاً (الزرُّ في بطاقته يبقى). */
private const val RATE_PROMPT_WINDOW_MS = 48L * 60 * 60 * 1000

/** **سُلّم في آخر ٤٨ ساعة؟** — وبلا وقت تسليمٍ لا سؤال. */
internal fun deliveredRecently(o: com.rahalgo.shared.customer.MyOrder, now: Long): Boolean {
    val at = o.deliveredAt?.let { com.rahalgo.customer.BoundaryScheduler.parseIso(it) } ?: return false
    return now - at <= RATE_PROMPT_WINDOW_MS
}

// **مفتاحُ ما قُرّر فيه من «شارك موقعك المباشر»** — سطرٌ واحدٌ بترتيبه.
private const val KEY_LIVE_DECIDED = "decided"

/**
 * ══════════════════════════════════════════════════════════════════════
 * **طلباتُ الزبون — الجاري وحدَه أو المنتهي وحدَه**
 * ══════════════════════════════════════════════════════════════════════
 *
 * # ولماذا نموذجٌ واحدٌ لشاشتين
 *
 * **«طلباتي» و«سجلّ الطلبات» بابٌ واحدٌ بشرطٍ مختلف** (`open_only`) —
 * **ونموذجان يعنيان نسختين من ترجمة الحال ومن حسبة المهلة**، تُصلَح
 * إحداهما وتبقى الأخرى.
 *
 * # ولا يُخلط الجاري بالمنتهي
 *
 * **من بحث عن طلبٍ يجري وسط مئةٍ منتهيةٍ لا يجده** — **ومن فتح
 * «طلباتي» فوجده فارغاً ظنّ أنّ طلبَه ضاع.**
 */
class OrdersViewModel(app: Application) : AndroidViewModel(app) {

    private val api = CustomerApi(AppCore.get().api)

    var open by mutableStateOf<List<MyOrder>>(emptyList())
        private set

    var history by mutableStateOf<List<MyOrder>>(emptyList())
        private set

    // ══════════════════════════════════════════════════════════════════
    // **ترقيمُ سجلّ الطلبات** (`CAF-14`، `CUST-14-026`)
    // ══════════════════════════════════════════════════════════════════
    //
    // **كان يُطلب أوّلُ ثلاثين فقط** — **فمن تجاوز طلباتُه الثلاثين لم
    // يرَ أقدمَها أبداً.** فتُجلب صفحةٌ صفحةً عند بلوغ آخر القائمة،
    // **بلا تكرارِ بطاقةٍ وبلا خلطِ ترتيب** (`mergeById`).
    var historyHasMore by mutableStateOf(false)
        private set

    var loadingMore by mutableStateOf(false)
        private set

    private var loadedCount = 0
    private var lastPage = 1

    /**
     * **من قيّمه من طلباته** — ومنه يُعرف أين يُعرض زرُّ النجوم.
     *
     * **ولا يُقرأ من الطلب نفسه**: المحرّكُ لا يرسل `rated` في القائمة.
     */
    var rated by mutableStateOf<Set<String>>(emptySet())
        private set

    // ══════════════════════════════════════════════════════════════════
    // **وأيُّ طلبٍ يُسأل صاحبُه عن رأيه الآن**
    // ══════════════════════════════════════════════════════════════════
    //
    // (قرارُ المالك ٢٠٢٦-٠٨-١٥: «لا يظهر التقييمُ بشكلٍ تلقائيّ بعد
    //  استلام الطلب، وهيك المفروض».)
    //
    // **والزرُّ وحدَه لا يكفي**: الطلبُ المسلَّمُ ينزل إلى «سجلّ
    // الطلبات» — **فمن أراد أن يقيّم يفتح القائمةَ ثمّ السجلَّ ثمّ
    // يبحث عن طلبه.** ولا يفعلها أحد.
    //
    // **واللحظةُ التي يُقيَّم فيها هي لحظةُ الاستلام** — وبعدها بساعةٍ
    // يكون قد نسي.
    // ══════════════════════════════════════════════════════════════════
    // **سؤالٌ تلقائيٌّ مرّةً واحدة — ثمّ الزرُّ لمن أراد** (Batch 4)
    // ══════════════════════════════════════════════════════════════════
    //
    // **الطلبُ المسلَّمُ غيرُ المقيَّم يُسأل تلقائيّاً مرّةً واحدةً فقط.** وإغلاقُ
    // النافذة (رجوع) يُثبَّت دائماً فلا يعود يُسأل عند الإقلاعِ الباردِ أو
    // العودةِ أو النبضةِ أو إعادةِ الوصلِ أو تبديلِ اللسانِ أو إعادةِ التشغيل.
    // **والزرُّ «قيّم الطلب» يبقى في بطاقة الطلب المسلَّم** (`OrdersScreen.onRate`،
    // محكومٌ بـ `!in rated` لا بالسؤال التلقائيّ) فلا يُحرَم التقييمَ لاحقاً.
    var askRate by mutableStateOf<MyOrder?>(null)
        private set

    // **والتخزينُ دائمٌ ومحدود** (SharedPreferences): يُقلَّم في كلّ جلبٍ إلى ما
    // في السجلّ الحاليِّ وغيرِ المقيَّم، فلا ينمو بلا حدّ.
    private val prefs = app.getSharedPreferences("rate_prompts", Application.MODE_PRIVATE)
    private var autoPrompted: Set<String> =
        runCatching { prefs.getStringSet(KEY_AUTO_PROMPTED, emptySet())!!.toSet() }.getOrDefault(emptySet())

    // **ولا يُسأل إلّا طلبٌ واحدٌ في الجلسة** — فلا تتوالى النوافذ.
    private var autoPromptShownThisSession = false

    private fun persistAutoPrompted() {
        runCatching { prefs.edit().putStringSet(KEY_AUTO_PROMPTED, autoPrompted).apply() }
    }

    /** **يُغلق نافذةَ السؤال التلقائيّ** — والطلبُ مُثبَّتٌ سلفاً فلا يُسأل ثانيةً. */
    fun dismissRate() {
        askRate = null
    }

    /**
     * **رايةُ السحب وحدَه** — لا `busy` العامّة.
     *
     * (طلبُ المالك ٢٠٢٦-٠٨-١٨: «عند سحب الشاشة إلى الأسفل يتحدّث
     *  البرنامج، تحسّباً لأمرِ تحديثٍ لحظيٍّ لم يصل».)
     *
     * **و`busy` تُرفع في كلّ جلبٍ داخليّ** — فلو قادت الدوّارةَ
     * **لَظهرت من تلقائها كلَّما وصلت نبضةُ تحديث.**
     */
    var refreshing by mutableStateOf(false)
        private set

    /** **يُنعش بسحبةٍ** — ويُطفئ رايتَه مهما وقع. */
    fun refresh() {
        if (refreshing) return
        refreshing = true
        viewModelScope.launch {
            runCatching {
                val p = api.orders(openOnly = false, page = 1)
                open = p.orders.filterNot { it.status in ENDED }
                history = p.orders.filter { it.status in ENDED }
                loadedAt = android.os.SystemClock.elapsedRealtime()
                noteQuoteChanges(open)
                stopEndedShare(open)
                lastPage = 1
                loadedCount = p.orders.size
                historyHasMore = loadedCount < p.total
                error = ""
            }.onFailure { error = apiError(getApplication(), it as Exception) }
            refreshing = false
        }
    }

    var busy by mutableStateOf(false)
        private set

    /**
     * **فعلٌ في الجوّ** (إلغاء · تقييم · شكوى · تأكيدُ سعر · رفضُه) — **غيرُ `busy`.**
     *
     * **كانت الأفعالُ تُردّ إن كان `busy`** — و`busy` يُرفع مع كلّ جلبٍ، والجلبُ يقع مع كلّ
     * نبضةٍ حيّة؛ **فتُغلق النافذةُ ويضيع الفعلُ بصمت** (تدقيقُ ٢٠٢٦-١٠-٢٨).
     * **فالجلبُ في الخلفيّة لا يمنع فعلاً، وفعلٌ يمنع تكرارَ نفسِه وحدَه.**
     */
    var acting by mutableStateOf(false)
        private set

    var error by mutableStateOf("")
        private set

    /**
     * **خطأُ فعلٍ لا خطأُ جلب** — ولا تمحوه إعادةُ القراءة.
     *
     * **وقع في تطبيق السائق (٢٠٢٦-٠٨-١٣)**: الإلغاءُ يسقط فيُكتب خطؤه،
     * **ثمّ يُعاد الجلبُ فيمسحه** — فيرى صاحبُه أنّ شيئاً لم يقع.
     */
    var actionError by mutableStateOf("")
        private set

    // **قبل `init` لا بعده** — `init` ينادي `load()` فوراً على الخيط الرئيسيّ، وخانةٌ تُعلَن
    // بعده تكون `null` لحظتها فينهار التطبيقُ عند الفتح (قِيس على جهاز المالك ٢٠٢٦-١٠-٢٧).
    /**
     * **لحظةُ آخرِ جلبٍ للقائمة** — بساعة التشغيل. **ومهلةُ الإلغاء (`cancel_seconds_left`)
     * تُحسب منها** فيمشي العدّادُ والشاشةُ مفتوحة (تدقيقُ ٢٠٢٦-١٠-٢٧).
     */
    var loadedAt by mutableStateOf(0L)
        private set

    /** **أوصل أوّلُ جواب؟** — وقبله لا يُقال «لا طلبات» بل يُنتظر. */
    var loadedOnce by mutableStateOf(false)
        private set

    init {
        load()
        // **وما يتبدّل يُقرأ** — الوصلةُ الحيّةُ تقول «تغيّر شيء».
        viewModelScope.launch { Refresh.tick.drop(1).collect { load() } }
    }

    fun load() {
        busy = true
        viewModelScope.launch {
            try {
                // ══════════════════════════════════════════════════════
                // **والحالُ تحكم لا العمودُ وحدَه**
                // ══════════════════════════════════════════════════════
                //
                // **`open_only` في المحرّك يقرأ `closed_at IS NULL`** —
                // **وصفوفٌ أُغلقت قبل أن يُكتب هذا العمودُ تُقرأ
                // جارية.** (شكوى المالك ٢٠٢٦-٠٨-١٥: رأى «تعذّر» في
                // «طلباتي».)
                //
                // **والنهاياتُ خمسٌ تعرفها الحالُ نفسُها** — فلا يرى
                // الزبونُ طلباً منتهياً بين الجارية، **ولا يُنتظر
                // ترحيلُ بيانات.**
                val p = api.orders(openOnly = false, page = 1)
                val all = p.orders
                open = all.filterNot { it.status in ENDED }
                history = all.filter { it.status in ENDED }
                loadedAt = android.os.SystemClock.elapsedRealtime()
                noteQuoteChanges(open)
                stopEndedShare(open)
                lastPage = 1
                loadedCount = all.size
                historyHasMore = loadedCount < p.total
                // **ومن قيّم لا يُسأل ثانية** — نداءٌ ثانٍ كما في الويب.
                // **وسقوطُه لا يُسقط الطلبات**: أسوأُ ما يقع أن يظهر
                // زرُّ نجومٍ يردّ «قيّمتَه من قبل».
                rated = runCatching {
                    api.ratings().ratings.filter { it.rated }.map { it.orderId }.toSet()
                }.getOrDefault(rated)

                // **تُقلَّم القائمةُ الدائمة** — يُطرح ما قُيّم (كفاه الخادمُ) وما
                // خرج من السجلّ الحاليّ، فتبقى محدودةً بحجم السجلّ لا تنمو.
                val historyIds = history.map { it.id }.toSet()
                val prunedPrompted = autoPrompted.intersect(historyIds) - rated
                if (prunedPrompted != autoPrompted) {
                    autoPrompted = prunedPrompted
                    persistAutoPrompted()
                }

                // **سؤالٌ تلقائيٌّ واحدٌ في الجلسة، ومرّةً واحدةً لكلّ طلب.**
                // **الأحدثُ المسلَّمُ غيرُ المقيَّم ولم يُسأل** — يُثبَّت فورَ
                // اختياره فلا يُسأل ثانيةً ولو مات التطبيقُ قبل أن يُغلَق.
                // **ولا تُعاد النافذةُ على نبضةٍ أو إعادةِ وصلٍ أو عودة** لأنّ
                // الطلبَ صار في `autoPrompted` الدائمة والجلسةُ سُئلت مرّةً.
                if (!autoPromptShownThisSession) {
                    // **والقديمُ لا يُسأل** (تجربةُ المالك ٢٠٢٦-١١-١٢): كان يُسأل عن #1200 ثمّ #1199
                    // عند كلّ فتحة — طلبٌ أقدمُ في كلّ مرّة. **فلا سؤالَ إلّا لما سُلّم في آخر ٤٨ ساعة.**
                    val now = System.currentTimeMillis()
                    val cand = history.firstOrNull {
                        it.status == "delivered" && it.id !in rated && it.id !in autoPrompted &&
                            deliveredRecently(it, now)
                    }
                    if (cand != null) {
                        askRate = cand
                        autoPrompted = autoPrompted + cand.id
                        persistAutoPrompted()
                        autoPromptShownThisSession = true
                    }
                }
                error = ""
            } catch (e: Exception) {
                error = apiError(getApplication(), e)
            }
            busy = false
            loadedOnce = true
        }
    }

    fun clearAction() {
        actionError = ""
    }

    /**
     * loadMore **يجلب الصفحةَ التاليةَ من السجلّ** (`CAF-14`، `CUST-14-026`).
     *
     * **ولا يُعاد نداءٌ في الجوّ** (`loadingMore`)، **ولا يُطلب ما لا مزيدَ
     * بعده** (`historyHasMore`). **والدمجُ يمنع التكرار ويحفظ الترتيب**
     * (`mergeById`) — **فسحبةٌ زائدةٌ لا تكرّر بطاقةً ولا تقلب صفّا.**
     */
    fun loadMore() {
        if (loadingMore || !historyHasMore || busy) return
        loadingMore = true
        viewModelScope.launch {
            try {
                val next = lastPage + 1
                val p = api.orders(openOnly = false, page = next)
                open = mergeById(open, p.orders.filterNot { it.status in ENDED })
                history = mergeById(history, p.orders.filter { it.status in ENDED })
                lastPage = next
                loadedCount += p.orders.size
                // **وصفحةٌ فارغةٌ تُنهي الترقيم** — **ولا حلقةَ لا تقف.**
                historyHasMore = p.orders.isNotEmpty() && loadedCount < p.total
            } catch (e: Exception) {
                // **وسقوطُ صفحةٍ إضافيّةٍ لا يمسح ما عُرض** — يبقى ما حُمّل.
                actionError = apiError(getApplication(), e)
            }
            loadingMore = false
        }
    }

    /**
     * **يُلغي طلباً في مهلته — بلا سبب.**
     *
     * **والمهلةُ من الخادم** (`cancel_seconds_left`) — **وحسبةٌ في
     * الشاشة تخالفه بعد أوّل تعديلِ إعداد.**
     */
    /** **رفضُ السعر الجديد** — الطلبُ باقٍ، والمكتبُ يقرّر (قرارُ المالك ٢٠٢٦-١٠-١٥). */
    // ══════════════════════════════════════════════════════════════════
    // **«موقعك الصح هون؟»** (قرارُ المالك ٢٠٢٦-١٠-٢١)
    // ══════════════════════════════════════════════════════════════════
    //
    // **حفظ السائقُ بابَ بنايته فوجده بعيداً عن نقطته** — يُسأل مرّةً: نعم ⇒ نقطةُ عنوانه
    // تصير الباب؛ لا ⇒ لا يُسأل ثانيةً. **ولا تتغيّر بلا موافقته.**
    val pendingDropoffFix: MyOrder?
        get() = (open + history).firstOrNull { it.dropoffSuggestLat != null && it.id !in fixAnswered }

    private var fixAnswered by mutableStateOf(setOf<String>())
    private var fixAccepted = setOf<String>()

    fun answerDropoffFix(order: MyOrder, accept: Boolean) {
        fixAnswered = fixAnswered + order.id
        if (accept) fixAccepted = fixAccepted + order.id
        viewModelScope.launch {
            // **وزرُّ الموافقة يُغلق النافذةَ قبلها** (`ConfirmDialog`: onDismiss ثمّ onConfirm) — فكان
            // «لا» يصل الخادمَ أوّلاً فيمحو الاقتراح وتردّ الموافقةُ ٤٠٩ (شُهد على الجهاز ٢٠٢٦-١٠-٢١).
            // **فالرفضُ ينتظر دورةً**: إن تبعته موافقةٌ في الضغطة نفسها تُرك.
            if (!accept) {
                kotlinx.coroutines.yield()
                if (order.id in fixAccepted) return@launch
            }
            try {
                if (accept) {
                    api.acceptDropoffFix(order.id)
                    Flash.ok(getApplication<Application>().getString(R.string.dropoff_fix_done))
                } else {
                    api.dismissDropoffFix(order.id)
                }
            } catch (e: Exception) {
                Flash.fail(apiError(getApplication(), e))
            }
            load()
        }
    }

    /**
     * **تبديلُ شو بيندفع من المحفظة** (قرارُ المالك ٢٠٢٦-١١-٠٩) — لحد ما يوصل الكابتن للباب.
     * **ويُرسَل المجموعُ الذي رآه** — فإن تغيّر ردّ المحرّكُ `order_changed` ويُعاد الجلب.
     */
    fun changeWalletScope(order: MyOrder, scope: String, payShamcash: Boolean? = null, tip: Long? = null) {
        if (acting) return
        acting = true
        actionError = ""
        val slot = "wallet_scope:" + order.id
        val key = Attempt.key(slot)
        viewModelScope.launch {
            try {
                api.changeWalletScope(order.id, scope, order.total, key, payShamcash = payShamcash, tip = tip)
                Attempt.clear(slot)
                Flash.ok(getApplication<Application>().getString(R.string.ord_pay_changed))
            } catch (e: Exception) {
                if (com.rahalgo.ui.isDecided(e)) Attempt.clear(slot)
                actionError = apiError(getApplication(), e)
                Flash.fail(actionError)
            }
            acting = false
            load()
        }
    }

    fun rejectQuote(orderId: String) {
        if (acting) return
        acting = true
        actionError = ""
        viewModelScope.launch {
            try {
                api.rejectQuote(orderId)
                Flash.ok(getApplication<Application>().getString(R.string.ord_quote_rejected_sent))
            } catch (e: Exception) {
                actionError = apiError(getApplication(), e)
                Flash.fail(actionError)
            }
            acting = false
            load()
        }
    }

    /** **و`onDone` يُنادى عند النجاح وحدَه** — فتُغلق النافذةُ بعد أن يقع الفعل لا قبله. */
    fun cancel(orderId: String, onDone: () -> Unit = {}) {
        if (acting) return
        acting = true
        actionError = ""
        viewModelScope.launch {
            try {
                api.cancel(orderId)
                onDone()
            } catch (e: Exception) {
                actionError = apiError(getApplication(), e)
            }
            acting = false
            load()
        }
    }

    /** **يمسح من سجلّه** (قرارُ المالك ٢٠٢٦-١٢-٠٧) — طلباً بعينه، أو الكلَّ لمّا يكون المعرّفُ فارغاً. */
    fun hide(orderId: String, onDone: () -> Unit = {}) {
        if (acting) return
        acting = true
        actionError = ""
        viewModelScope.launch {
            try {
                if (orderId.isEmpty()) api.hideFinishedOrders() else api.hideOrder(orderId)
                Flash.ok(getApplication<Application>().getString(R.string.ord_hide_done))
                onDone()
            } catch (e: Exception) {
                actionError = apiError(getApplication(), e)
            }
            acting = false
            load()
        }
    }

    /** **«اطلب مرة تانية»** — يعيد أصناف الطلب المُسلَّم إلى السلّة ويفتحها إن دخل شيء (`Reorder`). */
    var reordering by mutableStateOf(false)
        private set

    fun reorder(order: MyOrder, openCart: () -> Unit) {
        if (reordering) return
        reordering = true
        viewModelScope.launch {
            val app = getApplication<Application>()
            val r = Reorder.run(api, order)
            reordering = false
            when {
                r.added == 0 -> Flash.fail(app.getString(R.string.ord_reorder_none))
                else -> {
                    if (r.skipped > 0) Flash.fail(app.getString(R.string.ord_reorder_partial))
                    openCart()
                }
            }
        }
    }

    fun rate(orderId: String, stars: Int, driverStars: Int?, onDone: () -> Unit = {}) {
        if (acting) return
        acting = true
        actionError = ""
        viewModelScope.launch {
            try {
                api.rate(orderId, stars, driverStars)
                // **قُيّم فيُغلَق السؤالُ التلقائيّ** — والخادمُ يصير المرجعَ
                // (`rated`)، فيختفي زرُّ «قيّم الطلب» ولا يُسأل ثانيةً.
                askRate = null
                onDone()
            } catch (e: Exception) {
                // **«قيّمتَه من قبل» تُغلق النافذة** (٢٠٢٦-١٠-١٧) — كان الخطأُ يُبقيها مفتوحةً
                // فتعود بعد كلّ «إرسال»؛ **والخادمُ يقول إنّه مقيَّم فهو مقيَّم.**
                if (e is ApiClient.ApiException && e.body.code == "already_rated") {
                    rated = rated + orderId
                    askRate = null
                    onDone()
                } else {
                    actionError = apiError(getApplication(), e)
                }
            }
            acting = false
            load()
        }
    }

    // ══════════════════════════════════════════════════════════════════
    // **الشكوى — أسبابٌ مصنّفةٌ لا نصٌّ حرّ**
    // ══════════════════════════════════════════════════════════════════
    //
    // **ومن السبب يُشتقّ الذنبُ والتعويض** — ونصٌّ حرٌّ يُقرأ بيدٍ
    // بشريّةٍ ثمّ يُصنَّف بالظنّ.

    var reasons by mutableStateOf<List<ComplaintReason>>(emptyList())
        private set

    /** **«عم نجيب» أم «ما قدرنا»** — كانت النافذةُ تعلق على «تجلب الأسباب…» إن سقط النداء. */
    var reasonsLoading by mutableStateOf(false)
        private set
    var reasonsFailed by mutableStateOf(false)
        private set

    fun loadReasons(orderId: String) {
        // **وتُصفَّر قبل كلّ فتحة** — وإلّا ظهرت أسبابُ الطلب السابق حتّى تصل الجديدة.
        reasons = emptyList()
        reasonsFailed = false
        reasonsLoading = true
        viewModelScope.launch {
            runCatching { api.complaintReasons(orderId).reasons }
                .onSuccess { reasons = it }
                .onFailure { reasonsFailed = true }
            reasonsLoading = false
        }
    }

    fun complain(orderId: String, reason: String, note: String, onDone: () -> Unit = {}) {
        if (acting) return
        acting = true
        actionError = ""
        viewModelScope.launch {
            try {
                api.complain(orderId, reason, note)
                // **ونجاحُها يُقال** — وإلّا ظنّ أنّها لم تصل فاشتكى ثانية.
                Flash.ok(getApplication<Application>().getString(R.string.ord_complain_sent))
                onDone()
            } catch (e: Exception) {
                actionError = apiError(getApplication(), e)
            }
            acting = false
            load()
        }
    }

    // ══════════════════════════════════════════════════════════════════
    // **تأكيدُ عرض الطلب المخصَّص واختيارُ الدفع** (Batch 2c)
    // ══════════════════════════════════════════════════════════════════
    //
    // **الزبونُ يؤكّد المبلغَ والنسخةَ اللذين رآهما.** **فإن تبدّل العرضُ
    // بينهما ردّ المحرّكُ `quote_changed`** — فيُجلب الجديدُ ويُقال «راجِعه»
    // لا خطأٌ عامّ (`L`). **والمحرّكُ سلطان**: المحفظةُ لا تُقبَل بلا رصيدٍ
    // كافٍ، ويُحجَز فوراً. **ومفتاحُ المحاولة يحمله** فلا يُؤكَّد مرّتين.
    //
    // **و`method` واحدٌ من ثلاثة** (قرارُ المالك ٢٠٢٦-١١-٢٠): `cash` · `delivery` «التوصيل من المحفظة
    // والباقي كاش» · `full` «الكل من المحفظة». (و`wallet` القديمُ بلا نطاقٍ = «التوصيل».)
    fun confirmQuote(order: MyOrder, method: String, tip: Long = 0L) {
        if (acting) return
        acting = true
        actionError = ""
        val slot = "confirm:" + order.id
        val key = Attempt.key(slot)
        val scope = when (method) {
            "full" -> "full"
            "delivery", "wallet" -> "delivery"
            else -> "none"
        }
        val payment = if (scope == "none") "cash" else "wallet"
        viewModelScope.launch {
            try {
                api.confirmQuote(
                    order.id, payment, order.total, order.quoteVersion, key, scope,
                    tip.takeIf { it > 0 && scope != "none" },
                )
                Attempt.clear(slot)
                Flash.ok(
                    getApplication<Application>().getString(
                        when (scope) {
                            "delivery" -> R.string.ord_confirmed_delivery
                            "full" -> R.string.ord_confirmed_wallet
                            else -> R.string.ord_confirmed_cash
                        },
                    ),
                )
            } catch (e: Exception) {
                if (e is ApiClient.ApiException && e.body.code == "quote_changed") {
                    Attempt.clear(slot)
                    Flash.ok(getApplication<Application>().getString(R.string.ord_quote_stale))
                } else {
                    if (com.rahalgo.ui.isDecided(e)) Attempt.clear(slot)
                    actionError = apiError(getApplication(), e)
                    Flash.fail(actionError)
                }
            }
            acting = false
            load()
        }
    }

    // ══════════════════════════════════════════════════════════════════
    // **إشعارُ الزبون بتغيُّر العرض لحظيّاً** (Batch 2c: F/G/H/I)
    // ══════════════════════════════════════════════════════════════════
    //
    // **الوصلةُ الحيّةُ تُعيد الجلبَ فتُحدَّث البطاقةُ وحدَها** (`F`)؛ **وهنا
    // يُقال ما تغيّر لمن كان قد أكّد**: خُفّض المبلغُ فبقي تأكيدُه (`I`)، أو
    // تغيّر فبطل ويجب أن يُعيد التأكيد (`G`/`H`). **ومن لم يكن أكّد لا يُزعَج.**
    private var prevQuotes = mapOf<String, QuoteSnap>()

    private fun noteQuoteChanges(orders: List<MyOrder>) {
        val next = HashMap<String, QuoteSnap>()
        for (o in orders) {
            if (o.kind != "custom") continue
            val confirmedNow = o.quoteConfirmedAt != null && o.quoteConfirmedVersion == o.quoteVersion
            next[o.id] = QuoteSnap(o.quoteVersion, o.total, confirmedNow)
            val prev = prevQuotes[o.id] ?: continue
            if (o.quoteVersion <= prev.version) continue // لا تغيّرَ حقيقيّ في العرض
            when {
                confirmedNow && o.total < prev.total ->
                    Flash.ok(
                        getApplication<Application>()
                            .getString(R.string.ord_quote_decreased, com.rahalgo.ui.money(o.total)),
                    )
                prev.confirmedNow && !confirmedNow ->
                    Flash.ok(getApplication<Application>().getString(R.string.ord_quote_increased))
            }
        }
        prevQuotes = next
    }

    private data class QuoteSnap(val version: Long, val total: Long, val confirmedNow: Boolean)

    // ══════════════════════════════════════════════════════════════════
    // **نافذةُ تأكيد السعر — وما أغلقه الزبونُ لا يُعاد عليه** (قرارُ المالك ٢٠٢٦-١٠-١٥)
    // ══════════════════════════════════════════════════════════════════
    //
    // **الإغلاقُ يُذكر بالطلب ونسخة عرضه معاً** — فإن تبدّل العرضُ عادت النافذة،
    // **ولا يُعاد السؤالُ عن النسخة نفسِها في الجلسة.** **والذاكرةُ في الجلسة وحدَها**
    // (لا تخزينَ دائم): **من فتح التطبيقَ من جديدٍ يُسأل ثانيةً** — والتسليمُ
    // موقوفٌ على جوابه.
    private var quoteDismissed by mutableStateOf<Set<String>>(emptySet())

    private fun quoteKey(o: MyOrder) = o.id + ":" + o.quoteVersion

    /** **أوّلُ طلبٍ جارٍ ينتظر تأكيدَ سعره ولم يُغلَق سؤالُه** — و`null` لا سؤال. */
    val pendingQuote: MyOrder?
        get() = open.firstOrNull { quotePending(it) && quoteKey(it) !in quoteDismissed }

    /** **يُغلق النافذةَ لهذه النسخة** — والقسمُ في البطاقة باقٍ. */
    fun dismissQuote(order: MyOrder) {
        quoteDismissed = quoteDismissed + quoteKey(order)
    }

    // ══════════════════════════════════════════════════════════════════
    // **«شارك موقعك المباشر» — مرّةً واحدةً لكلّ طلب** (قرارُ المالك ٢٠٢٦-١٠-١٦)
    // ══════════════════════════════════════════════════════════════════
    //
    // **والقرارُ يُذكر بالطلب** — شارك أو قال «العنوان صحيح» — **ويُحفظ دائماً**
    // (`SharedPreferences`)، فلا يُسأل ثانيةً بعد إعادة التشغيل. **والحكمُ في
    // `LiveSharePolicy`** — دوالُّ صافيةٌ تُختبر.
    private val livePrefs = app.getSharedPreferences("live_share", Application.MODE_PRIVATE)

    private var liveDecided by mutableStateOf(
        runCatching {
            com.rahalgo.customer.live.LiveSharePolicy.decode(livePrefs.getString(KEY_LIVE_DECIDED, ""))
        }.getOrDefault(emptyList()),
    )

    /** **الطلبُ الذي يُسأل صاحبُه الآن أن يشارك موقعَه** — و`null`: لا سؤال. */
    val pendingLiveShare: MyOrder?
        get() = com.rahalgo.customer.live.LiveSharePolicy.pending(open, liveDecided)

    /**
     * **يُذكر جوابُه** — والمشاركةُ نفسُها تبدأ من الغلاف بعد الإذن (`MainActivity`).
     */
    fun decideLiveShare(order: MyOrder) {
        liveDecided = com.rahalgo.customer.live.LiveSharePolicy.remember(liveDecided, order)
        runCatching {
            livePrefs.edit().putString(
                KEY_LIVE_DECIDED, com.rahalgo.customer.live.LiveSharePolicy.encode(liveDecided),
            ).apply()
        }
    }

    /**
     * **ووصل الطلبُ أو انتهى فتقف المشاركة** — والمحرّكُ يرفضها أصلاً بعد النهاية،
     * **وهنا تقف في لحظة القراءة** لا بعد نقطةٍ تُردّ.
     */
    private fun stopEndedShare(open: List<MyOrder>) {
        val sharing = com.rahalgo.customer.live.LiveShare.activeOrderId ?: return
        if (!com.rahalgo.customer.live.LiveSharePolicy.keepSharing(sharing, open)) {
            com.rahalgo.customer.live.LiveShare.stop(getApplication())
        }
    }
}

/**
 * **نهاياتُ الطلب** — كما يعرفها المحرّك (`orders/statuses.go: terminal`).
 *
 * **ونسختان تفترقان يومَ تُزاد حال** — فتظهر في الجاري وفي السجلّ معا،
 * **أو لا تظهر في أيّهما.**
 */
val ENDED = setOf("delivered", "cancelled", "failed", "rejected", "refunded")

/**
 * mergeById **يضمّ صفحةً جديدةً إلى ما عُرض — بلا تكرارٍ وبحفظ الترتيب** —
 * `CAF-14` · `CUST-14-026`.
 *
 * **دالّةٌ صافيةٌ تُقاس بلا جهاز**: **الموجودُ أوّلاً كما هو، ثمّ الجديدُ
 * الذي لم يُرَ بعدُ بترتيبه.** **وطلبٌ يصل في صفحتين (سباقُ إنعاش) لا
 * يُعرض بطاقتين.**
 */
fun mergeById(existing: List<MyOrder>, incoming: List<MyOrder>): List<MyOrder> {
    if (incoming.isEmpty()) return existing
    val seen = existing.mapTo(HashSet()) { it.id }
    return existing + incoming.filter { seen.add(it.id) }
}
