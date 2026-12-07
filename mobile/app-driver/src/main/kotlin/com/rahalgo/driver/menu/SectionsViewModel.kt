package com.rahalgo.driver.menu

import android.app.Application
import com.rahalgo.ui.apiError
import android.util.Log
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.lifecycle.AndroidViewModel
import androidx.lifecycle.viewModelScope
import com.rahalgo.driver.R
import com.rahalgo.driver.data.Backend
import com.rahalgo.ui.Refresh
import com.rahalgo.shared.model.CashPage
import com.rahalgo.shared.model.DriverMe
import com.rahalgo.shared.model.Reputation
import com.rahalgo.shared.net.ApiClient
import kotlinx.coroutines.flow.drop
import kotlinx.coroutines.launch

/**
 * ══════════════════════════════════════════════════════════════════════
 * **أقسامُ القائمة — عقلٌ واحدٌ لها كلِّها**
 * ══════════════════════════════════════════════════════════════════════
 *
 * (قرارُ المالك ٢٠٢٦-٠٨-١٣: «ابدأ بملء الأقسام من الويب» · «ركّز جيّداً
 *  على المركزيّة بكلّ شيء».)
 *
 * # لماذا واحدٌ لا سبعة
 *
 * **سبعةُ نماذجَ لسبعة أقسامٍ تعني سبعَ نسخٍ من الشيء نفسه**: حالُ
 * تحميلٍ، وحالُ فشلٍ، وترجمةُ رمز الخطأ إلى عربيّة. **ومن أصلح واحدةً
 * ترك ستّا.**
 *
 * **ولا يُجلب إلّا ما فُتح**: من فتح «صندوقي» لا تُنادى دردشاتُه ولا
 * مكافآتُه — **وسبعةُ نداءاتٍ عند كلّ فتحةٍ تستنزف حزمةَ سائقٍ في
 * الشارع.**
 *
 * # وما لا يُعاد جلبُه
 *
 * **نصوصُ الصفحات تُجلب مرّةً وتبقى**: شروطُ الاستخدام لا تتبدّل بين
 * فتحتين، **ونداءٌ عند كلّ فتحةٍ لوثيقةٍ ثابتةٍ عملٌ بلا فائدة.**
 */
class SectionsViewModel(app: Application) : AndroidViewModel(app) {

    private val backend = Backend.of(getApplication())

    init {
        // ══════════════════════════════════════════════════════════════
        // **وما يتبدّل يُبطَل — لا يبقى محفوظاً إلى الأبد**
        // ══════════════════════════════════════════════════════════════
        //
        // **من سلّم طلباً ثمّ فتح صندوقَه وجده كما كان** — والحركةُ وقعت.
        // **ورقمٌ في المال يُعرض قديماً أسوأُ من رقمٍ لا يُعرض.**
        //
        // **ولا يُعاد الجلبُ هنا** — يُمحى المحفوظُ فحسب، **فيُجلب حين
        // يُفتح القسم** لا وهو مطويّ: سائقٌ في رحلته لا يُنادى له سبعةُ
        // نداءات.
        //
        // **ونصوصُ الصفحات تبقى** — في عقلها هي، ولا تتبدّل بتسليم طلب.
        viewModelScope.launch {
            Refresh.tick.drop(1).collect {
                // **ويُعاد ما كان محمَّلاً صامتاً** (٢٠٢٦-١٠-٠٦) — كان يُمحى فيبقى المفتوحُ على دوّارٍ ثمّ
                // «تعذّر»، **لأنّ الشاشةَ المفتوحةَ لا تطلبه ثانية.** والمطويُّ لا يُنادى له.
                //
                // **ومن حمّل أقدمَ لا يُرجَع إلى الصفحة الأولى** — كانت كلُّ نبضةٍ
                // تمحو ما حمّله بـ«حمّل أقدم». **والحركةُ لا رقمَ لها يُدمج به**،
                // فيبقى الكشفُ كما هو ويُحدَّث الصندوقُ وحدَه.
                val c = cash
                if (c != null && c.page > 1) {
                    runCatching { me = backend.driver.me() }
                } else if (c != null && !cashMoreBusy) {
                    runCatching { cash = backend.driver.cash(); me = backend.driver.me() }
                }
                if (c != null) runCatching { orderDebts = backend.driver.orderDebts() }
                if (reputation != null) runCatching { reputation = backend.me.reputation() }
            }
        }
    }

    /** **البندُ المعروضُ الآن** — ومنه يُعرف ما يُجلب. */
    var busy by mutableStateOf(false)
        private set

    /** **خطأُ آخر نداء** — بعربيّةٍ تُقرأ لا برمزٍ إنكليزيّ. */
    var error by mutableStateOf("")
        private set

    var cash by mutableStateOf<CashPage?>(null)
        private set

    /** **«إلك عالمكتب»** — يُجلب مع الكشف، **وتعذّرُه لا يُسقط الكشفَ** (يبقى فارغاً فلا بطاقة). */
    var orderDebts by mutableStateOf<com.rahalgo.shared.model.OrderDebts?>(null)
        private set

    /** **دورةُ قبض المستحقّات** — تُجلب مع الكشف، **وتعذّرُها لا يُسقطه** (فلا بطاقة). */
    var payout by mutableStateOf<com.rahalgo.shared.model.PayoutCycle?>(null)
        private set

    var payoutBusy by mutableStateOf(false)
        private set

    var payoutError by mutableStateOf("")
        private set

    /** **يحفظ الدورةَ المختارة** ثمّ يعيد قراءتها. */
    fun setPayoutCycle(cycle: String) {
        if (payoutBusy || payout?.cycle == cycle) return
        payoutBusy = true
        payoutError = ""
        viewModelScope.launch {
            try {
                backend.driver.setPayoutCycle(cycle)
                payout = backend.driver.payoutCycle()
            } catch (e: kotlinx.coroutines.CancellationException) {
                throw e
            } catch (e: Exception) {
                payoutError = describe(e)
            }
            payoutBusy = false
        }
    }

    /** **سقفُ صندوقه وما فيه** — من `driver/me`، وهو ما يقرؤه الويب. */
    var me by mutableStateOf<DriverMe?>(null)
        private set

    var reputation by mutableStateOf<Reputation?>(null)
        private set

    /**
     * **يجلب ما يلزم هذا البندَ وحدَه.**
     *
     * **ولا يُعاد ما وصل** — إلّا أن يُطلب صراحةً (`force`) من زرّ
     * «أعد المحاولة».
     */
    fun open(item: MenuItem, force: Boolean = false) {
        error = ""
        when (item) {
            MenuItem.Cash -> if (force || cash == null) load {
                cash = backend.driver.cash()
                me = backend.driver.me()
                orderDebts = runCatching { backend.driver.orderDebts() }.getOrNull()
                payout = runCatching { backend.driver.payoutCycle() }.getOrNull()
            }
            MenuItem.Tickets -> if (force || reputation == null) load { reputation = backend.me.reputation() }
            // **والدردشاتُ والسجلُّ لهما عقلُهما** — رُفعت الدردشاتُ
            // إلى `:ui` (٢٠٢٦-٠٨-١٤) **لأنّ كلَّ دورٍ يدردش.**
            // **والأهدافُ والدردشاتُ والسجلُّ لها عقولُها** — رُفعت
            // الأهدافُ إلى `:ui` (٢٠٢٦-٠٨-١٤): **السائقُ له هدفٌ
            // والمندوبُ له هدف**، والمقياسُ يختلف والمعنى واحد.
            MenuItem.Rewards, MenuItem.Chats, MenuItem.History, MenuItem.AddLandmark -> Unit
        }
    }

    /** **صفحةُ الكشف التالية في الطريق.** */
    var cashMoreBusy by mutableStateOf(false)
        private set

    /**
     * **يجلب الحركاتِ الأقدم ويضيفها** — كان الكشفُ يقول «عرض ٢٠ من ٥٠» ولا يُري الباقي،
     * **فمن اختلف مع المكتب على حركةٍ قديمة لا يجدها.**
     */
    fun loadMoreCash() {
        val cur = cash ?: return
        if (cashMoreBusy || cur.entries.size >= cur.total) return
        cashMoreBusy = true
        viewModelScope.launch {
            try {
                val next = backend.driver.cash(cur.page + 1)
                val now = cash ?: cur
                cash = now.copy(
                    entries = now.entries + next.entries,
                    total = next.total,
                    page = next.page.coerceAtLeast(cur.page + 1),
                )
            } catch (e: Exception) {
                error = describe(e)
            }
            cashMoreBusy = false
        }
    }

    private fun load(block: suspend () -> Unit) {
        busy = true
        viewModelScope.launch {
            try {
                block()
                error = ""
            } catch (e: Exception) {
                error = describe(e)
            }
            busy = false
        }
    }

    /**
     * **رمزُ الخطأ بعربيّة** — ومن رأى `unauthorized` ظنّ التطبيق معطوبا.
     *
     * **ومجهولُه يُعرض برمزه** لا يُبتلع: **من رآه أبلغ عنه**، ومن ابتلعه
     * ترك شاشةً صامتةً لا يُعرف سببُها.
     */
    /** **الرمزُ بعربيّة** — من الخريطة المركزيّة (`data/ApiErrors.kt`). */
    private fun describe(e: Exception): String = apiError(getApplication(), e)
}
