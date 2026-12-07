package com.rahalgo.ui

import android.app.Application
import com.rahalgo.design.Rahal
import android.util.Log
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.size
import androidx.compose.material3.Icon
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.lerp
import androidx.compose.ui.res.painterResource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.lifecycle.AndroidViewModel
import androidx.lifecycle.viewModelScope
import com.rahalgo.shared.model.Payout
import com.rahalgo.shared.model.WalletStatement
import com.rahalgo.shared.model.WalletTx
import com.rahalgo.shared.net.ApiClient
import kotlinx.coroutines.flow.drop
import kotlinx.coroutines.launch

/**
 * ══════════════════════════════════════════════════════════════════════
 * **محفظتُه — رصيدُه وحركاتُه وطلباتُ سحبه**
 * ══════════════════════════════════════════════════════════════════════
 *
 * (قرارُ المالك ٢٠٢٦-٠٨-١٣: «يجب أن نبني المحفظة بنفس الويب، بنفس
 *  المحتويات وبنفس الموجود».)
 *
 * # ورقمٌ بلا حركاتٍ لا يُصدَّق
 *
 * **كان الرصيدُ رقماً في الشريط وسطراً في اللوحة** — ومن رآه نقص **لا
 * يعرف أين ذهب.** فيسأل المكتب، **والمكتبُ يفتح لوحتَه ليقرأ له ما كان
 * يستطيع قراءتَه بنفسه.**
 *
 * # والإشارةُ هي الخبر
 *
 * **موجبٌ له وسالبٌ عليه** — ولونان يقولانها قبل أن يُقرأ الرقم.
 *
 * # والسحبُ يُطلب ولا يقع
 *
 * **المالُ لا يخرج بضغطة**: يُطلب، **وتقرّره المالية.** ومن ظنّ أنّه
 * صُرف فذهب يشتري به **يقع في ما لا يُستدرَك.** فيُقال حالُ كلّ طلب
 * وقرارُه.
 */
data class WalletState(
    val statement: WalletStatement? = null,
    /** **اسمُ صاحب الكشف ورقمُه** — ورقةٌ بلا اسمٍ لا تُقدَّم حجّة. */
    val name: String = "",
    val phone: String = "",
    /** **اسمُ المنصّة ورقمُ دعمها** — لترويسة الورقة وذيلها. */
    val platform: String = "",
    val support: String = "",
    /**
     * **شعارُ المنصّة مدسوساً في الصفحة** (`data:` URI) — أو فارغ.
     *
     * (شكوى المالك ٢٠٢٦-٠٨-١٣: «كأنّه ما جاب لوغو المنصّة، جاب لوغو فيه
     *  حرف ر».)
     *
     * **ولا يُترك للعارض أن يُنزّله**: الطباعةُ تبدأ حين تنتهي الصفحة،
     * **والصورةُ قد تصل بعدها** فتُطبع ورقةٌ بلا علامة.
     */
    val logo: String = "",
    val payouts: List<Payout> = emptyList(),
    val busy: Boolean = false,
    val error: String = "",
    val done: String = "",
    /** **شام كاش** (للزبون وحدَه): معلوماتُ الحساب وآخرُ طلبات الشحن. */
    val sham: com.rahalgo.shared.customer.ShamcashOverview? = null,
    val shamBusy: Boolean = false,
    val shamError: String = "",
    val shamDone: Boolean = false,
    val receiptId: String? = null,
    val receiptBusy: Boolean = false,
)

class WalletViewModel(app: Application) : AndroidViewModel(app) {

    var state by mutableStateOf(WalletState())
        private set

    /** **مدى الكشف** — و«الكلّ» يعني بلا حدّين. */
    var range by mutableStateOf(Range.Month)
        private set

    private val backend = AppCore.get()

    /** **يبدّل المدى ويُعيد الجلب** — واسمٌ لا يصطدم بواضع الخاصّيّة. */
    fun pickRange(r: Range) {
        range = r
        load()
    }

    init {
        load()
        viewModelScope.launch { Refresh.tick.drop(1).collect { load() } }
    }

    fun load() {
        viewModelScope.launch {
            state = try {
                val st = backend.me.wallet(rangeQuery())
                val po = runCatching { backend.me.payouts() }.getOrDefault(state.payouts)
                val me = runCatching { backend.account.summary() }.getOrNull()
                // **واسمُ المنصّة من إعداداتها لا من الشيفرة** — يبدّله
                // المالكُ من لوحته فتتبدّل الورقة.
                val plat = runCatching { backend.auth.platform() }.getOrNull()
                // **والشعارُ يُجلَب مرّةً ويبقى** — لا مع كلّ فتحة.
                val logo = if (state.logo.isEmpty() && !plat?.logo.isNullOrEmpty()) {
                    dataUri(AppCore.get().media(plat.logo).orEmpty())
                } else {
                    state.logo
                }
                state.copy(
                    statement = st,
                    payouts = po,
                    name = me?.fullName ?: state.name,
                    phone = me?.phone ?: state.phone,
                    platform = plat?.name ?: state.platform,
                    support = plat?.supportPhone ?: state.support,
                    logo = logo,
                    error = "",
                )
            } catch (e: Exception) {
                state.copy(error = describe(e))
            }
        }
    }

    /**
     * **يطلب سحباً** — بمفتاحِ منع تكرارٍ يُولَّد مرّةً لكلّ محاولة.
     *
     * **وشبكةٌ تنقطع بعد الإرسال وقبل الردّ تجعل الإصبعَ يعيد الضغط** —
     * فيُحجَز المبلغُ مرّتين. **والمفتاحُ يجعل الثانيةَ لا شيء.**
     */
    fun requestPayout(amount: Long, note: String) {
        if (state.busy || amount <= 0) return
        state = state.copy(busy = true, error = "", done = "")
        val key = java.util.UUID.randomUUID().toString()
        viewModelScope.launch {
            state = try {
                backend.me.requestPayout(amount, note.trim(), key)
                val st = backend.me.wallet(rangeQuery())
                val po = runCatching { backend.me.payouts() }.getOrDefault(state.payouts)
                Refresh.bump()
                state.copy(
                    statement = st,
                    payouts = po,
                    busy = false,
                    done = getApplication<Application>().getString(R.string.wal_requested),
                )
            } catch (e: Exception) {
                state.copy(busy = false, error = describe(e))
            }
        }
    }

    private val customerApi by lazy { com.rahalgo.shared.customer.CustomerApi(backend.api) }

    /** **يجلب معلومات شام كاش وطلباتي** — للزبون وحدَه، وفشلُه صامتٌ (الزرُّ يغيب). */
    fun loadShamcash() {
        viewModelScope.launch {
            runCatching { customerApi.shamcash() }.getOrNull()?.let { state = state.copy(sham = it) }
        }
    }

    /** **يفتح نموذجاً نظيفاً** للشحن بشام كاش. */
    fun resetShamcashForm() {
        state = state.copy(shamError = "", shamDone = false, receiptId = null)
    }

    /** **يرفع صورةَ الإيصال أوّلاً** — ومعرّفُها يُرسَل مع الطلب. */
    fun uploadShamcashReceipt(bytes: ByteArray) {
        if (state.receiptBusy) return
        state = state.copy(receiptBusy = true, shamError = "")
        viewModelScope.launch {
            state = try {
                val r = customerApi.uploadShamcashReceipt("receipt_" + System.currentTimeMillis() + ".jpg", bytes)
                state.copy(receiptBusy = false, receiptId = r.id)
            } catch (e: Exception) {
                state.copy(receiptBusy = false, shamError = describe(e))
            }
        }
    }

    /** **بصفة المتجر** (`as: merchant`) — يضبطها `WalletScreen(shamcashTopup = true)` بتطبيق المتجر. */
    var shamcashAs: String? = null

    /** **يرسل طلبَ الشحن** — بمفتاحِ محاولةٍ يُولَّد مرّةً لكلّ ضغطة (كالسحب). */
    fun submitShamcashTopup(amount: Long, txn: String) {
        if (state.shamBusy || amount <= 0 || txn.isEmpty()) return
        state = state.copy(shamBusy = true, shamError = "")
        val key = java.util.UUID.randomUUID().toString()
        val receipt = state.receiptId
        viewModelScope.launch {
            state = try {
                customerApi.requestShamcashTopup(amount, txn, receipt, key, shamcashAs)
                val fresh = runCatching { customerApi.shamcash() }.getOrNull() ?: state.sham
                state.copy(shamBusy = false, shamDone = true, sham = fresh, receiptId = null)
            } catch (e: Exception) {
                state.copy(shamBusy = false, shamError = describe(e))
            }
        }
    }

    /**
     * **حدّا المدى كما يقرؤهما المحرّك** (`?from=&to=`).
     *
     * **و«الكلّ» بلا حدّين** — والمحرّكُ يفتحهما فيردّ ما عنده حتّى
     * سقفه، **ويقول إن قصّ.**
     *
     * **والتقويمُ محلّيٌّ لا عالميّ**: من يسأل عن «هذا الشهر» يعني شهرَه
     * هو، **وشهرٌ يُحسب بتوقيت غرينتش يبدأ عنده قبل منتصف الليل بساعتين
     * أو بعده** — فتغيب حركةُ ليلةٍ أو تُزاد.
     */
    private fun rangeQuery(): String {
        if (range == Range.All) return ""
        val cal = java.util.Calendar.getInstance()
        if (range == Range.Prev) cal.add(java.util.Calendar.MONTH, -1)
        val f = java.text.SimpleDateFormat("yyyy-MM-dd", java.util.Locale.US)
        cal.set(java.util.Calendar.DAY_OF_MONTH, 1)
        val from = f.format(cal.time)
        cal.set(java.util.Calendar.DAY_OF_MONTH, cal.getActualMaximum(java.util.Calendar.DAY_OF_MONTH))
        return "?from=" + from + "&to=" + f.format(cal.time)
    }

        /** **اللوغو بايتاتٍ** — والدالّةُ في `DocPrint`، يستعملها التقريرُ أيضاً. */
    private suspend fun dataUri(url: String): String =
        DocPrint.dataUri(backend.api, url)

    /**
     * **الرمزُ بعربيّة** — من الخريطة المركزيّة.
     *
     * **و`validation` هنا «مبلغٌ غير صالح»** وفي غيرها «حقلٌ ناقص» —
     * **رمزٌ عامٌّ يعني في شاشةٍ شيئاً وفي أخرى غيرَه**، فيُمرَّر وحدَه.
     */
    private fun describe(e: Exception): String = apiError(
        getApplication(),
        e,
        mapOf("validation" to R.string.wal_bad_amount),
    )
}

@Composable
fun WalletScreen(
    vm: WalletViewModel,
    /**
     * ══════════════════════════════════════════════════════════════════
     * **أيسحب صاحبُ هذه المحفظة؟**
     * ══════════════════════════════════════════════════════════════════
     *
     * **السائقُ يقبض ما كسبه** — والزبونُ لا: **رصيدُه يُنفَق لا
     * يُقبَض** (وهو نصُّ صفحة الويب حرفا).
     *
     * **وزرُّ سحبٍ يُعرض لمن لا يستطيع أن يسحب أسوأُ من غيابه**:
     * يُملأ نموذجٌ ثمّ يُردّ، **أو يظنّ أنّ في حسابه مالاً يُصرف له.**
     *
     * **ووسيطٌ لا شاشةٌ ثانية**: نسختان لمحفظةٍ واحدة تفترقان — يُصلَح
     * تنسيقُ حركةٍ في إحداهما **وتبقى الأخرى تعرضها كما كانت.**
     */
    payouts: Boolean = true,
    /**
     * **«تسوية من الإدارة» بدل «تعويض» — وبلا ملاحظة المكتب** (قرارُ المالك
     * ٢٠٢٦-١٠-٠٤، البند ٣): ولا كلمةَ «تعويض» في نصٍّ يراه السائق، **وملاحظةُ
     * الموظّف داخليّةٌ لا تُعرض له**. تطبيقُ السائق وحدَه يمرّرها.
     */
    neutralCompensation: Boolean = false,
    /** **بطاقةُ «كيف بشحن محفظتي؟»** (قرارُ المالك ٢٠٢٦-١١-١١) — للزبون وحدَه: لا زرَّ شحنٍ له، الشحنُ عند فريق المنصة. */
    topUpInfo: Boolean = false,
    /** **سهمُ رجوعٍ وعنوان «محفظتك» فوقها** — و`null` بلا رأس كما كانت. */
    onBack: (() -> Unit)? = null,
    /**
     * **شحنُ المتجر بشام كاش** (قرارُ المالك ٢٠٢٦-١١-٢٦) — لتطبيق المتجر وحدَه: زرُّ الشحن تحت زرّي السحب
     * والكشف، والمشحونُ «رصيد شحن» للتوصيل والديون **ما بينسحب** (حدُّ السحب `withdrawable`).
     * المندوبُ والسائقُ بلاه (الخادمُ يردّهم ٤٠٣).
     */
    shamcashTopup: Boolean = false,
) {
    val s = vm.state
    val st = s.statement?.let { raw ->
        if (!neutralCompensation) raw
        else raw.copy(transactions = raw.transactions.map { t ->
            if (t.kind == "compensation") t.copy(kind = "adjustment", note = "") else t
        })
    }
    if (st == null) {
        // **وإعادةُ التحميل بضغطة** — لا سطرٌ أحمرُ بلا مخرج.
        LoadState(loading = s.error.isEmpty(), error = s.error, onRetry = vm::load)
        return
    }

    var asking by rememberSaveable { mutableStateOf(false) }
    var statement by rememberSaveable { mutableStateOf(false) }
    var shamOpen by rememberSaveable { mutableStateOf(false) }
    val shamOn = topUpInfo || shamcashTopup
    androidx.compose.runtime.LaunchedEffect(shamOn) {
        vm.shamcashAs = if (shamcashTopup) "merchant" else null
        if (shamOn) vm.loadShamcash()
    }
    val shamInfo = s.sham?.info?.takeIf { shamOn && it.topupEnabled }

    if (shamOpen && shamInfo != null) {
        ShamcashTopupScreen(
            vm,
            shamInfo,
            onBack = { shamOpen = false; vm.loadShamcash(); vm.load() },
            hint = if (shamcashTopup) R.string.sham_step_hint_merchant else R.string.sham_step_hint,
        )
        return
    }

    if (statement) {
        StatementView(vm, st, onBack = { statement = false })
        return
    }

    Column(
        Modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(Rahal.space.lg),
    ) {
        if (onBack != null) {
            PageHeader(stringResource(R.string.top_wallet), onBack)
            Spacer(Modifier.height(Rahal.space.sm))
        }
        if (s.error.isNotEmpty()) Note(s.error, Rahal.colors.danger)
        if (s.done.isNotEmpty()) Note(s.done, Rahal.colors.success)

        // ══════════════════════════════════════════════════════════════
        // **الرصيدُ كرتٌ في وسط الشاشة — وزرّان تحته**
        // ══════════════════════════════════════════════════════════════
        //
        // (قرارُ المالك ٢٠٢٦-٠٨-١٣: «المحفظة كرتٌ بنصّ الشاشة وتحتها
        //  الزرّان — طلب سحبٍ وكشف حساب».)
        //
        // **والرقمُ وحدَه في سطرٍ يُقرأ سطراً بين سطور** — والكرتُ يعزله
        // فيقع عليه البصرُ أوّلا، **وهو ما يفتح الشاشةَ لأجله.**
        BalanceHero(st.balance)

        // **والدينُ سطرٌ بسيطٌ تحت الرصيد** — للمتجر والمندوب والسائق (قرارُ المالك
        // ٢٠٢٦-١٠-١٥)، ولا يظهر لمن لا دينَ عليه.
        // (قرارُ المالك ٢٠٢٦-١٠-٠٤: «الدين اللي ما بينفهم بيصير شكوى».)
        if (st.debtTotal > 0) {
            Spacer(Modifier.height(Rahal.space.md))
            DebtLineText(st)
        }

        Spacer(Modifier.height(Rahal.space.md))
        // **وحدُّ السحب المتاحُ لا الرصيد** (قرارُ المالك ٢٠٢٦-١٠-١٥) — ما حُجز لطلبٍ مفتوحٍ
        // ليس له أن يطلبه ثانيةً. **ومحرّكٌ أقدمُ لا يرسله ⇒ الرصيد.**
        // **ورصيدُ شحن شام كاش ما بينسحب** (٢٠٢٦-١١-٢٦) — الحدُّ `withdrawable`، ومحرّكٌ أقدم ⇒ المتاح.
        val available = st.withdrawable ?: st.available ?: st.balance
        val reserved = st.reserved ?: 0
        if (payouts && st.topupLocked > 0) {
            Text(
                text = stringResource(R.string.wal_topup_locked, money(st.topupLocked)) + " · " +
                    stringResource(R.string.wal_withdrawable, money(available)),
                color = Rahal.colors.inkMuted,
                style = Rahal.type.caption,
                modifier = Modifier.fillMaxWidth(),
                textAlign = TextAlign.Center,
            )
            Spacer(Modifier.height(Rahal.space.md))
        }
        // **والمحجوزُ يُقال تحت الرصيد** (ملاحظةُ المالك ٢٠٢٦-١٠-١٥) — كان الزرُّ يُطفأ
        // بلا سبب حين يحجز طلبٌ مفتوحٌ كلَّ الرصيد، **فيُضغط فلا يقع شيءٌ ويُظنّ عطباً.**
        if (payouts && reserved > 0) {
            Text(
                text = stringResource(R.string.wal_reserved, money(reserved)),
                color = Rahal.colors.inkMuted,
                style = Rahal.type.caption,
                modifier = Modifier.fillMaxWidth(),
                textAlign = TextAlign.Center,
            )
            Spacer(Modifier.height(Rahal.space.md))
        }
        if (payouts && asking) {
            PayoutForm(vm, s, max = available, reserved = reserved, onDone = { asking = false })
        } else if (payouts) {
            // **والزرّان في صفٍّ متساويين** — لا واحدٌ فوق واحد: **فعلان
            // متكافئان يُقرآن متكافئين.**
            Row(horizontalArrangement = Arrangement.spacedBy(Rahal.space.md)) {
                RahalButton(
                    onClick = { asking = true },
                    enabled = !s.busy && available > 0,
                    modifier = Modifier.weight(1f),
                ) {
                    Text(
                        stringResource(
                            if (available <= 0 && reserved > 0) R.string.wal_payout_pending
                            else R.string.wal_ask_payout,
                        ),
                    )
                }
                RahalOutlineButton(
                    onClick = { statement = true },
                    modifier = Modifier.weight(1f),
                ) { Text(stringResource(R.string.wal_statement)) }
            }
        } else if (shamInfo != null) {
            // **شحنُ شام كاش وكشفُ الحساب في صفٍّ واحدٍ متساويين** (طلبُ المالك ٢٠٢٦-١١-٢٥) —
            // **والشحنُ هو المملوءُ لأنّه الفعلُ الأوّل**، وكشفُ الحساب إخراجُ ورقة.
            Row(horizontalArrangement = Arrangement.spacedBy(Rahal.space.md)) {
                RahalButton(
                    onClick = { vm.resetShamcashForm(); shamOpen = true },
                    modifier = Modifier.weight(1f),
                ) { Text(stringResource(R.string.sham_topup_btn)) }
                RahalOutlineButton(
                    onClick = { statement = true },
                    modifier = Modifier.weight(1f),
                ) { Text(stringResource(R.string.wal_statement)) }
            }
        } else {
            // **ومن لا يسحب ولا يشحن له زرٌّ واحد** — يمتدّ عرضَ الشاشة: **زرٌّ
            // بنصف العرض بجانب فراغٍ يُقرأ أنّ شيئاً سقط.**
            RahalOutlineButton(
                onClick = { statement = true },
                modifier = Modifier.fillMaxWidth(),
            ) { Text(stringResource(R.string.wal_statement)) }
        }

        // **زرُّ شحن المتجر بشام كاش** تحت زرّي السحب والكشف — بعرض الشاشة، وجملةٌ تقول إنّه ما بينسحب.
        if (payouts && shamcashTopup && shamInfo != null && !asking) {
            Spacer(Modifier.height(Rahal.space.md))
            RahalOutlineButton(
                onClick = { vm.resetShamcashForm(); shamOpen = true },
                modifier = Modifier.fillMaxWidth(),
            ) { Text(stringResource(R.string.sham_topup_btn)) }
            Text(
                text = stringResource(R.string.sham_merchant_hint),
                color = Rahal.colors.inkMuted,
                style = Rahal.type.caption,
                modifier = Modifier.fillMaxWidth().padding(top = Rahal.space.xs),
                textAlign = TextAlign.Center,
            )
        }

        if (payouts && s.payouts.isNotEmpty()) {
            SectionHeader(stringResource(R.string.wal_payouts))
            // **مجموعةٌ واحدةٌ بفواصل** — لا بطاقةٌ لكلّ سطر: القائمةُ تُقرأ قائمة.
            RahalCard(padding = Rahal.space.none) {
                s.payouts.forEachIndexed { i, p ->
                    if (i > 0) RahalDivider(inset = Rahal.space.lg)
                    PayoutRow(p)
                }
            }
        }

        if (topUpInfo || (shamcashTopup && shamInfo != null)) s.sham?.requests?.let { ShamcashRequestsList(it) }

        if (topUpInfo) {
            Spacer(Modifier.height(Rahal.space.lg))
            // **بطاقةٌ مضغوطة** — أيقونةٌ وجملتان، لا فقرةٌ تحتلّ نصفَ الشاشة.
            RahalCard(variant = CardVariant.Tinted, tone = StatusTone.Info) {
                Row(verticalAlignment = Alignment.Top, horizontalArrangement = Arrangement.spacedBy(Rahal.space.md)) {
                    IconBox(R.drawable.ic_info, Rahal.colors.brand)
                    Column(Modifier.weight(1f)) {
                        Text(
                            stringResource(R.string.wal_topup_title),
                            color = Rahal.colors.ink,
                            style = Rahal.type.cardTitle,
                        )
                        Text(
                            stringResource(R.string.wal_topup_body),
                            color = Rahal.colors.inkMuted,
                            style = Rahal.type.caption,
                        )
                    }
                }
            }
        }

        SectionHeader(stringResource(R.string.wal_txs))
        if (st.transactions.isEmpty()) {
            Empty(stringResource(R.string.wal_no_txs), icon = R.drawable.ic_wallet)
        } else {
            RahalCard(padding = Rahal.space.none) {
                st.transactions.forEachIndexed { i, t ->
                    if (i > 0) RahalDivider(inset = Rahal.space.lg)
                    TxRow(t)
                }
            }
        }

        // **وناقصٌ يقول إنّه ناقص** — كشفٌ قُصّ عند السقف ولا يقول
        // **يُقرأ كاملا**، فيُجمع فلا يساوي الرصيد.
        if (st.truncated) {
            Spacer(Modifier.height(Rahal.space.md))
            Text(
                stringResource(R.string.wal_truncated),
                color = Rahal.colors.inkMuted,
                style = Rahal.type.caption,
            )
        }
        Spacer(Modifier.height(Rahal.space.xxl))
    }
}

@Composable
private fun PayoutForm(vm: WalletViewModel, s: WalletState, max: Long, reserved: Long, onDone: () -> Unit) {
    var amount by remember { mutableStateOf("") }
    var note by remember { mutableStateOf("") }
    val value = amount.trim().toLongOrNull() ?: 0

    LabeledField(
        label = stringResource(R.string.wal_amount),
        value = amount,
        onValueChange = { amount = it.filter(Char::isDigit) },
        keyboardType = androidx.compose.ui.text.input.KeyboardType.Number,
        leadingIcon = R.drawable.ic_banknotes,
    )
    Spacer(Modifier.height(Rahal.space.sm))
    // **وسقفُه المتاحُ للسحب** — ويُقال قبل الإرسال: نداءٌ يذهب ليعود بخطأٍ
    // **يعرفه الجهازُ نفسُه** يُضيّع ثانيتين ويستهلك حزمة.
    Text(
        text = stringResource(R.string.wal_max, money(max)),
        color = if (value > max) Rahal.colors.danger else Rahal.colors.inkMuted,
        style = Rahal.type.caption,
    )
    // **وما حُجز لطلبٍ مفتوحٍ يُقال باسمه** — فلا يُقرأ نقصاً في الرصيد.
    if (reserved > 0) {
        Text(
            text = stringResource(R.string.wal_reserved, money(reserved)),
            color = Rahal.colors.inkMuted,
            style = Rahal.type.caption,
        )
    }
    Spacer(Modifier.height(Rahal.space.sm))
    LabeledField(
        label = stringResource(R.string.wal_note),
        value = note,
        onValueChange = { note = it },
        singleLine = false,
        minLines = 2,
    )
    Spacer(Modifier.height(Rahal.space.md))
    Row(horizontalArrangement = Arrangement.spacedBy(Rahal.space.sm)) {
        RahalButton(
            onClick = { vm.requestPayout(value, note); onDone() },
            enabled = !s.busy && value in 1..max,
            modifier = Modifier.weight(1f),
        ) { Text(stringResource(R.string.wal_send)) }
        RahalOutlineButton(onClick = onDone, modifier = Modifier.weight(1f)) {
            Text(stringResource(R.string.acc_delete_cancel))
        }
    }
}

@Composable
private fun PayoutRow(p: Payout) {
    val color = when {
        WalletLabels.payoutOk(p.status) -> Rahal.colors.success
        WalletLabels.payoutFailed(p.status) -> Rahal.colors.danger
        else -> Rahal.colors.inkMuted
    }
    Column(WalletRowModifier) {
        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
            Text(money(p.amount), style = Rahal.type.cardTitle)
            Text(payoutStatus(p.status), color = color, style = Rahal.type.label)
        }
        // **وقرارُ المالية يُقال** — من رُدّ طلبُه يسأل لماذا، **وصمتٌ
        // هنا يُرسله إلى المكتب ليسأل عمّا هو مكتوبٌ عندهم.**
        val why = p.decision.ifEmpty { p.note }
        if (why.isNotEmpty()) {
            Text(why, color = Rahal.colors.inkMuted, style = Rahal.type.caption)
        }
    }
}

/**
 * **سطرُ الحركة داخل بطاقةٍ واحدة** (إعادةُ التصميم ٢٠٢٦-١١-١١) — والفاصلُ بين الأسطر
 * لا بطاقةٌ لكلّ حركة: **عشرون بطاقةً متراصّةً تُقرأ ضجيجا**، والقائمةُ المجمّعةُ تُقرأ كشفا.
 */
private val WalletRowModifier: Modifier
    @Composable get() = Modifier
        .fillMaxWidth()
        .padding(horizontal = Rahal.space.lg, vertical = Rahal.space.md)

@Composable
private fun payoutStatus(status: String): String =
    stringResource(WalletLabels.payoutStatusRes(status))

@Composable
private fun TxRow(t: WalletTx) {
    val positive = t.amount >= 0
    // **اسمُ الحركة وتاريخُها في البداية، ومبلغُها في الطرف** (إعادةُ التصميم ٢٠٢٦-١١-١١) —
    // كشفُ حسابٍ يُقرأ كما يُقرأ في كلّ تطبيقِ مال: ما هي ← كم.
    //
    // (قرارُ المالك ٢٠٢٦-٠٨-١٣: «والسحبُ يكون مكتوباً: تمّ سحب الرصيد، والتاريخ أيضا».)
    // **والمحرّكُ يرسل `payout` و`driver_earning`** — مفاتيحُ آلةٍ لا تُعرض لعربيّ،
    // **والملاحظةُ تحت الاسم تقول لماذا**، والتاريخُ مع كلّ حركةٍ بأمر المالك.
    Row(
        WalletRowModifier,
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(Rahal.space.md),
    ) {
        // **أيقونةٌ بلون الإشارة** — النوعُ بالشكل، والدخلُ والخرجُ باللون، **ولا يُترك اللونُ وحدَه** (الإشارةُ مكتوبةٌ في المبلغ).
        IconBox(
            icon = txIcon(t.kind, positive),
            tint = if (positive) Rahal.colors.success else Rahal.colors.danger,
        )
        Column(Modifier.weight(1f)) {
            Text(kindLabel(t.kind), style = Rahal.type.bodyStrong, color = Rahal.colors.ink)
            if (t.note.isNotEmpty()) {
                Text(t.note, color = Rahal.colors.inkMuted, style = Rahal.type.caption)
            }
            Text(
                text = fmtWhen(t.createdAt),
                color = Rahal.colors.inkMuted,
                style = Rahal.type.meta,
            )
        }
        Column(horizontalAlignment = Alignment.End) {
            // **والإشارةُ قبل الرقم** — «‎+٣٠٠» تُقرأ ربحاً بنظرة.
            Text(
                text = (if (positive) "+" else "−") + money(kotlin.math.abs(t.amount)),
                color = if (positive) Rahal.colors.success else Rahal.colors.danger,
                style = Rahal.type.price,
            )
            t.orderNumber?.let {
                Text("#$it", color = Rahal.colors.inkMuted, style = Rahal.type.meta)
            }
        }
    }
}

/** **أيقونةُ الحركة بنوعها** — والمجهولُ بإشارته (زائدٌ أو ناقص). */
private fun txIcon(kind: String, positive: Boolean): Int = when (kind) {
    "topup" -> R.drawable.ic_wallet
    "order_payment" -> R.drawable.ic_cart
    "payout", "settlement", "advance" -> R.drawable.ic_banknotes
    "reward" -> R.drawable.ic_star
    "refund", "custom_goods_return" -> R.drawable.ic_return
    "penalty" -> R.drawable.ic_warning
    "driver_earning", "driver_fee_cash" -> R.drawable.ic_moto
    "tip" -> R.drawable.ic_heart
    else -> if (positive) R.drawable.ic_plus else R.drawable.ic_minus
}

/**
 * **بطاقةُ الرصيد** — تدرّجٌ بلون العلامة مع دائرتين شفّافتين، على نسق بطاقة جوائز «رحّال غو».
 * **والنصُّ `onBrand` فوق التدرّج**: التدرّجُ يغمق في الفاتحة ويفتح في الغامقة فيبقى التباين.
 */
@Composable
private fun BalanceHero(balance: Long) {
    val top = Rahal.colors.brand
    val on = Rahal.colors.onBrand
    val bottom = if (Rahal.colors.dark) lerp(top, Rahal.colors.onPanel, 0.30f) else lerp(top, Rahal.colors.panel, 0.60f)
    Column(
        Modifier
            .fillMaxWidth()
            .shadow(Rahal.elevation.raised, Rahal.shape.lg)
            .clip(Rahal.shape.lg)
            .background(Brush.linearGradient(listOf(top, bottom)))
            .drawBehind {
                drawCircle(on.copy(alpha = 0.08f), radius = size.minDimension * 0.55f, center = Offset(size.width * 0.12f, size.height * 0.05f))
                drawCircle(on.copy(alpha = 0.06f), radius = size.minDimension * 0.4f, center = Offset(size.width * 0.95f, size.height * 1.0f))
            }
            .padding(Rahal.space.xl),
    ) {
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(Rahal.space.md)) {
            IconBox(R.drawable.ic_wallet, on, size = Rahal.size.avatarSm)
            Text(stringResource(R.string.wal_balance), color = on.copy(alpha = 0.85f), style = Rahal.type.bodyStrong)
        }
        Spacer(Modifier.height(Rahal.space.lg))
        Text(
            text = money(balance),
            color = on,
            style = Rahal.type.display,
            fontWeight = FontWeight.Bold,
        )
    }
}

/** **اسمُ نوع الحركة بالعربيّة** — والمجهولُ يُعرض بمفتاحه ليُعرف. */
@Composable
private fun kindLabel(kind: String): String =
    // **ونوعٌ لم يُترجَم يُعرض بمفتاحه** — لا يُبتلع: **من رآه أبلغ
    // عنه**، ومن ابتلعه ترك سطراً بلا اسمٍ في كشف مال. (والقائمةُ في
    // `WalletLabels` — مصدرٌ واحدٌ للشاشة والكشف المطبوع.)
    stringResource(WalletLabels.kindRes(kind) ?: R.string.wal_k_other)

/**
 * **تاريخُ الحركة ووقتُها** — كما يقرؤه صاحبُها.
 *
 * **وكانت تُقصّ هنا بلا تحويل** على ظنِّ أنّ الطابعَ بإزاحة دمشق —
 * **والمحرّكُ يرسله بغرينتش** فقُرئت الحركةُ متأخّرةً ثلاثَ ساعات (فحصُ
 * القبول ٢٠٢٦-١٠-٠٣). **فصارت `whenText` المركزيّة** — تحوّل إلى دمشق.
 */
private fun fmtWhen(iso: String): String = whenText(iso)

/**
 * ══════════════════════════════════════════════════════════════════════
 * **كشفُ الحساب — بمدىً ورصيدَي طرفيه**
 * ══════════════════════════════════════════════════════════════════════
 *
 * (قرارُ المالك ٢٠٢٦-٠٨-١٣: «طلب سحبٍ · كشف حساب».)
 *
 * **ولا معنى لكشفٍ بلا افتتاحيٍّ وختاميّ**: من يبدأ من منتصف التاريخ
 * **يجمع الأسطر فلا تساوي رصيدَه** فيظنّ الخللَ في المنصّة.
 *
 * **والمدى ثلاثةُ أزرارٍ لا منتقي تاريخٍ** — سائقٌ يقف في الشارع لا
 * يفتح تقويماً، **وأكثرُ ما يُسأل عنه شهرٌ مضى أو هذا الشهر.**
 */
/** **«عليك كذا، بسبب كذا، وبينقطع من أول أرباح جاية».** */
@Composable
private fun DebtLineText(st: WalletStatement) {
    val causes = st.debts.map { debtCause(it.cause) }.distinct().joinToString("، ")
    Text(
        text = stringResource(R.string.wal_debt_line, money(st.debtTotal), causes),
        color = Rahal.colors.inkMuted,
        textAlign = TextAlign.Center,
        modifier = Modifier.fillMaxWidth(),
    )
}

@Composable
private fun debtCause(cause: String): String = when (cause) {
    "refund_merchant_earning", "refund_rep_commission" -> stringResource(R.string.wal_debt_refund)
    "returned_goods" -> stringResource(R.string.wal_debt_returned)
    "merchant_delivery_fee" -> stringResource(R.string.wal_debt_delivery)
    // **توصيلةٌ فشلت بذنب المستلِم والمحفظةُ لا تكفي** (قرارُ المالك ٢٠٢٦-١٠-١٥).
    "delivery_failed_recipient" -> stringResource(R.string.wal_debt_delivery_failed)
    "penalty_remainder" -> stringResource(R.string.wal_debt_penalty)
    "dispute_remainder" -> stringResource(R.string.wal_debt_dispute)
    // **عمولةُ المندوب من طلبٍ أُعفي متجرُه من عمولته** (قرارُ المالك ٢٠٢٦-١٠-٢٦، هجرة `0475`).
    "waived_rep_commission" -> stringResource(R.string.wal_debt_waived_rep)
    // **أجرٌ أو عمولةٌ عن طلبٍ سُجّل تسليمُه خطأً ثمّ أُلغي** (قرارُ المالك ٢٠٢٦-١٠-٢٨، هجرة `0481`).
    "undelivered_order" -> stringResource(R.string.wal_debt_undelivered)
    // **نقصُ حقّ المتجر بتعديل الطلب بعد الاستلام** (قرارُ المالك ٢٠٢٦-١١-٠٣، هجرة `0497`).
    "order_edit" -> stringResource(R.string.wal_debt_order_edit)
    // **عمولةُ طلب واتسابٍ ما كفاها رصيدُ المتجر** (قرارُ المالك ٢٠٢٦-١١-٠٨، هجرة `0524`).
    "whatsapp_order_commission" -> stringResource(R.string.wal_debt_whatsapp_commission)
    // **عمولةٌ ما دفعها المتجرُ للكابتن عند الاستلام** (قرارُ المالك ٢٠٢٦-١٢-٠٢، هجرة `0575`).
    "store_commission_unpaid" -> stringResource(R.string.wal_debt_store_commission)
    else -> stringResource(R.string.wal_debt_old)
}

@Composable
private fun StatementView(vm: WalletViewModel, st: WalletStatement, onBack: () -> Unit) {
    val context = androidx.compose.ui.platform.LocalContext.current
    // ══════════════════════════════════════════════════════════════════
    // **ولا زرَّ رجوعٍ في القسم — زرُّ النظام يكفي**
    // ══════════════════════════════════════════════════════════════════
    //
    // (قرارُ المالك ٢٠٢٦-٠٨-١٣: «أيُّ قسمٍ نضغط عليه يجب أن يفتح هو،
    //  ما يلزم كلَّ قسمٍ زرُّ رجوع».)
    //
    // **وإبهامُ من يستعمل أندرويد يعود بما تعوّد** — وزرٌّ في الشاشة
    // يزاحم ما يلزم، **ويوهم أنّ للرجوع طريقاً واحدا.**
    //
    // **والمُلتقِطُ يبقى ضروريّا**: بلاه يُغلق زرُّ النظام المحفظةَ
    // كلَّها **فيخرج من كشفه إلى تبويبٍ آخر** — والقصدُ أن يعود خطوةً
    // لا خطوتين.
    androidx.activity.compose.BackHandler(onBack = onBack)
    Column(
        Modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(Rahal.space.lg),
    ) {
        Row(
            Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.SpaceBetween,
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(
                stringResource(R.string.wal_statement),
                style = Rahal.type.sectionTitle,
            )
            val period = periodLabel(vm.range)
            Row(horizontalArrangement = Arrangement.spacedBy(Rahal.space.sm)) {
                // **والطباعةُ هي ما يجعل الكشفَ حجّة** — (سأل المالك
                // ٢٠٢٦-٠٨-١٣: «شو استفدنا من الكشف ما فيه طباعة؟»).
                // **ونظامُ أندرويد يعطي الطابعةَ و«حفظ كـPDF» معا.**
                RahalButton(onClick = {
                    StatementPrint.print(
                        context,
                        vm.state.name,
                        vm.state.phone,
                        st,
                        period,
                        vm.state.platform,
                        vm.state.support,
                        vm.state.logo,
                    )
                }) { Text(stringResource(R.string.wal_print)) }
            }
        }
        Spacer(Modifier.height(Rahal.space.md))
        Row(horizontalArrangement = Arrangement.spacedBy(Rahal.space.sm)) {
            for (r in Range.entries) {
                val on = vm.range == r
                RahalOutlineButton(
                    onClick = { vm.pickRange(r) },
                    modifier = Modifier.weight(1f),
                ) {
                    Text(
                        stringResource(r.label),
                        color = if (on) Rahal.colors.brand else Rahal.colors.inkMuted,
                    )
                }
            }
        }

        Spacer(Modifier.height(Rahal.space.md))
        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
            Text(stringResource(R.string.wal_opening), color = Rahal.colors.inkMuted)
            Text(money(st.opening))
        }
        Spacer(Modifier.height(Rahal.space.sm))
        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
            Text(stringResource(R.string.wal_closing), color = Rahal.colors.inkMuted)
            Text(money(st.closing), color = Rahal.colors.brand)
        }

        Spacer(Modifier.height(Rahal.space.md))
        RahalDivider()
        Spacer(Modifier.height(Rahal.space.md))
        if (st.transactions.isEmpty()) {
            Empty(stringResource(R.string.wal_no_txs), icon = R.drawable.ic_wallet)
        }
        st.transactions.forEach { TxRow(it) }
        if (st.truncated) {
            Spacer(Modifier.height(Rahal.space.md))
            Text(
                stringResource(R.string.wal_truncated),
                color = Rahal.colors.inkMuted,
                style = Rahal.type.caption,
            )
        }
        Spacer(Modifier.height(Rahal.space.xxl))
    }
}

/** **مدياتُ الكشف** — ثلاثةٌ تكفي من يقف في الشارع. */
enum class Range(val label: Int) {
    Month(R.string.wal_this_month),
    Prev(R.string.wal_prev_month),
    All(R.string.wal_all),
}

/** **اسمُ المدى كما يُكتب في الورقة.** */
@Composable
private fun periodLabel(r: Range): String = stringResource(r.label)
