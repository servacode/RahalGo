package com.rahalgo.customer.custom

import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.ui.draw.shadow
import android.app.Application
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.border
import androidx.compose.ui.draw.clip
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.size
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.produceState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.lifecycle.AndroidViewModel
import androidx.lifecycle.viewModelScope
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import com.rahalgo.customer.R
import com.rahalgo.customer.Serving
import com.rahalgo.design.Rahal
import com.rahalgo.shared.customer.CustomerApi
import com.rahalgo.shared.customer.NewCustom
import com.rahalgo.ui.AppCore
import com.rahalgo.ui.money
import com.rahalgo.shared.model.Address
import com.rahalgo.shared.model.TextLimits
import com.rahalgo.ui.AddressCard
import com.rahalgo.ui.Flash
import com.rahalgo.ui.Refresh
import com.rahalgo.ui.Screen
import com.rahalgo.ui.ScreenTitle
import com.rahalgo.ui.apiError
import com.rahalgo.ui.RahalButton
import kotlinx.coroutines.launch

/**
 * ══════════════════════════════════════════════════════════════════════
 * **طلبٌ خاصّ — ما ليس في المنصّة**
 * ══════════════════════════════════════════════════════════════════════
 *
 * (قرارُ المالك ٢٠٢٦-٠٨-٠٩: «الزبون يريد أكلاً من مطعمٍ محدَّد أو شيئاً
 *  من سوقٍ غير موجودٍ بالمتجر».)
 *
 * # ولا يُسأل عن سعرٍ ولا متجر
 *
 * **هو يطلب ما لا نعرف سعرَه** — والسائقُ يشتريه ويتّفق معه في المحادثة
 * بعد الإسناد. **وسؤالٌ لا جوابَ له يُوقف من يملأ نموذجا.**
 *
 * # والعنوانُ يُكتب ويُؤشَّر — كما في السلّة حرفاً بحرف
 *
 * **ونموذجان للعنوان يفترقان**: يُشدَّد في أحدهما ويبقى الآخرُ يقبل
 * عنواناً بلا نقطة، **فيُرسل السائقُ إلى لا مكان.**
 */
@Composable
fun CustomScreen(
    vm: CustomViewModel,
    /**
     * **عنوانُ التوصيل المختار** — الافتراضيُّ في حسابه.
     *
     * (طلبُ المالك ٢٠٢٦-٠٨-١٨: «يظهر العنوانُ المحفوظ أو إضافةُ
     *  عنوان».)
     *
     * **وكان يُسأل عنه نصّاً وتُلتقط نقطتُه في كلّ طلب** — **وسؤالُ ما
     * هو معروفٌ يُقرأ عدمَ ثقةٍ لا حرصا.**
     */
    address: Address?,
    /** **يفتح لوحةَ العناوين** — يختار أو يضيف. */
    onOpenAddresses: () -> Unit,
    /** **ما يُنادى بعد نجاح الطلب** — الانتقالُ إلى «طلباتي». */
    onSent: () -> Unit = {},
) {
    // **والمسوّدةُ في النموذج لا في الشاشة** (بلاغُ المالك ٢٠٢٦-١٠-١٩: «تفاصيل الطلب الخاص
    // عم تنمسح وقت يفوت ع اضافة عنوان») — لوحةُ العناوين تحلّ محلَّ الشاشة فتخرج من
    // التركيب، **وما حُفظ فيها بـ`rememberSaveable` يضيع.** والنموذجُ يبقى.
    var request by vm::draftRequest
    var notes by vm::draftNotes
    // **أمانةٌ أم مشتريات** (قرارُ المالك ٢٠٢٦-١٠-٠٣) — «إذا أمانة النظامُ يفهم أنّه ما في حقُّ
    // بضاعة، وإذا مشتريات في حقُّ بضاعة».
    var mode by vm::draftMode
    // **صاحبُ الأمانة ورقمُه** (قرارُ المالك ٢٠٢٦-١٠-٣٠) — يلغي خريطةَ الصباح: الزبونُ لا يعرف
    // أين الأمانة، **فيكتب من هي عنده ويطلب الموقعَ منه** كـ«إحضار» المتجر.
    var holderName by vm::draftHolderName
    var holderPhone by vm::draftHolderPhone
    var amanahDir by vm::draftAmanahDir
    val sending = mode == "amanah" && amanahDir == "send"
    // ══════════════════════════════════════════════════════════════════
    // **ولا تُختار طريقةُ الدفع هنا** — Batch 2c (قرارُ المالك)
    // ══════════════════════════════════════════════════════════════════
    //
    // **الطلبُ المخصَّصُ لا سعرَ له عند الإنشاء** — والمحفظةُ لا تُقبَل قبل
    // معرفة المبلغ كاملاً. **فيُقال «تُحدَّد بعد تحديد التكلفة»**، ويؤكّد
    // الزبونُ ويختار الدفعَ حين يصل العرضُ (`confirm-quote`). **والمحرّكُ
    // يستعمل نقداً افتراضاً آمناً**، ولا تُوحي الشاشةُ أنّ الزبونَ اختاره.
    //
    // **وسياسةُ الأجرة تُقرأ من الحال** (`Serving.customDelivery`) — تُجدَّد
    // عند فتح الشاشة كما تُجدَّد للسلّة.
    val scope = rememberCoroutineScope()
    LaunchedEffect(Unit) { Serving.refreshIfStale(scope) }
    // **وأهليّتُه لعرض التوصيل المجاني** (٢٠٢٦-١٠-٢٦) — تُقرأ عند الفتح.
    LaunchedEffect(Unit) { com.rahalgo.customer.FreeOffer.refresh(scope) }
    // **وأجرةُ المنطقة عند نقطة التسليم** (قرارُ المالك ٢٠٢٦-١٢-٠٦) — وتعذّرُها أو غيابُ النقطة: الإعدادُ العامّ.
    val zoneFee by produceState<com.rahalgo.shared.customer.CustomFeeQuote?>(null, address?.lat, address?.lng, mode) {
        value = null
        val a = address ?: return@produceState
        value = runCatching { vm.customFee(a.lat, a.lng, mode) }.getOrNull()
    }

    // ══════════════════════════════════════════════════════════════════
    // **ونجاحُ الإرسال يُفرِّغ ما كُتب ثمّ ينتقل**
    // ══════════════════════════════════════════════════════════════════
    //
    // (شكوى المالك ٢٠٢٦-٠٨-١٨ — انظر `CustomViewModel.send`.)
    //
    // **والتفريغُ هنا لا في النموذج**: الحقولُ حالُ شاشةٍ (`rememberSaveable`)
    // **ولا يملكها النموذج** — يعرف أنّ الإرسال وقع ولا يعرف ماذا كُتب.
    // ══════════════════════════════════════════════════════════════════
    // **وإشارةُ الإرسال تُستهلَك — وإلّا أغلقت القسمَ إلى الأبد**
    // ══════════════════════════════════════════════════════════════════
    //
    // (شكوى المالك ٢٠٢٦-٠٨-١٨: «بعدما أطلب طلباً خاصّاً يذهب إلى
    //  طلباتي، ثمّ زرُّ الطلب الخاصّ لا يعمل — يومض بدون أن يفتح صفحةَ
    //  الطلب الخاصّ».)
    //
    // # لماذا وقع
    //
    // **النموذجُ يعيش مع التطبيق لا مع الشاشة** — فيبقى `sent = 1` بعد
    // أوّل إرسال. **وكلَّما فُتح القسمُ من جديدٍ سرى الأثرُ فوراً**
    // فنادى `onSent()` فبدّل التبويبَ إلى «طلباتي».
    //
    // **فيومض القسمُ ولا يُفتح** — وهو ما رآه المالك: **لا خطأَ ولا
    // رسالة، بل بابٌ يُفتح ويُغلق في الإطار نفسِه.**
    //
    // # ولماذا يُستهلَك لا يُتذكَّر في الشاشة
    //
    // **راية «عالجتُها» في الشاشة تموت مع الشاشة** — فتعود صفراً عند
    // كلّ دخولٍ فيقع العطبُ نفسُه. **والإشارةُ حدثٌ يقع مرّةً**، ومن
    // أخذها أسقطها.
    //
    // **والرقمُ يبقى متصاعداً لا رايةً تُرفع**: من أرسل طلبين متتاليين
    // يُلتقط ثانيهما — يعود صفراً بعد الاستهلاك ثمّ يصير واحداً.
    LaunchedEffect(vm.sent) {
        if (vm.sent == 0) return@LaunchedEffect
        mode = "purchase"
        holderName = ""
        holderPhone = ""
        amanahDir = ""
        vm.resetAsk()
        request = ""
        notes = ""
        vm.consumeSent()
        onSent()
    }

    // **الزرُّ الأساسيُّ ثابتٌ تحت** (إعادةُ التصميم ٢٠٢٦-١١-١١) — كشريط السلّة: «أرسل الطلب» يُرى
    // من أوّل الصفحة وسببُ تعطيله فوقه، **والحقولُ تمرّ فوقه.**
    // **وما ينقص والزرُّ يُحسبان قبل الصفحة** — كلاهما في الشريط.
    val missing = if (mode != "amanah") emptyList() else buildList {
        if (amanahDir.isEmpty()) add(stringResource(R.string.cst_dir_missing))
        if (holderName.isBlank()) add(stringResource(if (sending) R.string.cst_recipient_name else R.string.cst_holder_name))
        if (holderPhone.count { it.isDigit() } < 9) add(stringResource(R.string.cst_holder_phone))
    }
    val needHolder = missing.isNotEmpty()
    androidx.compose.foundation.layout.Column(Modifier.fillMaxSize()) {
    Screen(Modifier.weight(1f)) {
        // **«اطلب أي شيء…» هي العنوان، ولا «طلب خاص» فوقها** (قرارُ المالك ٢٠٢٦-١٠-٣٠) —
        // واسمُ التبويب تحت يبقى «طلب خاص».
        // **عنوانٌ عاديّ بسطرٍ ثانويّ أصغر** (تدقيق D8، ٢٠٢٦-١١-١١): «طلب خاص» أو «أمانة» حسب الوضع،
        // والجملةُ الطويلةُ تحته شرحاً — كعنوان السلّة والطلبات.
        ScreenTitle(
            stringResource(if (mode == "amanah") R.string.cst_title_amanah else com.rahalgo.ui.R.string.nav_custom_order),
            stringResource(
                when {
                    sending -> R.string.cst_heading_amanah_send
                    mode == "amanah" -> R.string.cst_heading_amanah
                    else -> R.string.cst_heading
                },
            ),
        )

        // ══════════════════════════════════════════════════════════════
        // **والإغلاقُ يُقال قبل أن يكتب لا بعد أن يُرسل** (تدقيقُ ٢٠٢٦-١٠-٢٧)
        // ══════════════════════════════════════════════════════════════
        //
        // **كالسلّة تماماً** (`ServiceClosedBanner`): مفتاحُ الطلب الخاصّ من اللوحة
        // (`launch.customer_custom_orders`) ثمّ حالُ الاستقبال. **ونصُّ المالك يغلب.**
        val closedText = when {
            !Serving.customOrdersOpen ->
                Serving.launchNotice.trim().ifEmpty { stringResource(R.string.cst_closed) }
            !Serving.available -> com.rahalgo.customer.cart.servingText(androidx.compose.ui.platform.LocalContext.current)
            else -> ""
        }
        if (closedText.isNotEmpty()) {
            Spacer(Modifier.height(Rahal.space.md))
            com.rahalgo.ui.ServiceClosedBanner(closedText)
        }

        // **ولا «نوع الطلب» فوق الخيارين** — «مشتريات/أمانة» تشرح نفسَها (قرارُ المالك ٢٠٢٦-١٠-٣٠).
        Spacer(Modifier.height(Rahal.space.md))
        // **اختيارٌ لا فعلان** (إعادةُ التصميم ٢٠٢٦-١١-١١): كان زرّاً مملوءاً وآخرَ محدَّداً فيُقرآن
        // زرّين يفعلان شيئاً. **والمفتاحُ المقسومُ نفسُه الذي في «طلباتي».**
        com.rahalgo.ui.SegmentedToggle(
            options = listOf(stringResource(R.string.cst_mode_purchase), stringResource(R.string.cst_mode_amanah)),
            selected = if (mode == "amanah") 1 else 0,
            onSelect = { mode = if (it == 1) "amanah" else "purchase" },
        )
        // ══════════════════════════════════════════════════════════════
        // **«بدّي أبعت أمانة» أو «بدّي أستقبل أمانة»** (قرارُ المالك ٢٠٢٦-١١-١٩)
        // ══════════════════════════════════════════════════════════════
        //
        // «لازم في سؤال مربع ترسل امانة او تستقبل امانة مشان نعرف صح»: **أبعت** = الكابتن بياخدها من
        // عنواني ويوصّلها للشخص، **أستقبل** = بيجيبها من الشخص لعنواني. **ولا اختيارَ مسبق** — ما بينبعت
        // الطلب حتّى يختار.
        if (mode == "amanah") {
            Spacer(Modifier.height(Rahal.space.md))
            Text(stringResource(R.string.cst_dir_question), style = Rahal.type.sectionTitle)
            Spacer(Modifier.height(Rahal.space.sm))
            com.rahalgo.ui.SegmentedToggle(
                options = listOf(stringResource(R.string.cst_dir_send), stringResource(R.string.cst_dir_receive)),
                selected = when (amanahDir) {
                    "send" -> 0
                    "receive" -> 1
                    else -> -1
                },
                onSelect = { amanahDir = if (it == 0) "send" else "receive" },
            )
        }
        // **ولا سطرَ شرحٍ تحت النوع** (قرارُ المالك ٢٠٢٦-١٠-٣٠).
        Spacer(Modifier.height(Rahal.space.md))
        // **وحقلُ الطلب واسعٌ** — من يكتب «كيلو لحمة من ملحمة أبو أحمد
        // ونصف كيلو خبز» في سطرٍ واحدٍ لا يرى ما كتب.
        // **والمثالُ نصٌّ رماديٌّ داخلَ الحقل يزول بالكتابة** (قرارُ المالك ٢٠٢٦-١٠-٣٠) —
        // **والعنوانُ فوق الحقل لا داخلَه**: عنوانٌ داخلَه يُخفي المثالَ حتّى يُلمس.
        // **حقلٌ بعنوانٍ حقيقيّ (`label`) والمثالُ سطرٌ مساعدٌ تحته** (تدقيق D9، ٢٠٢٦-١١-١١) — لا
        // مثالٌ وحيدٌ يزول بالكتابة؛ وللأمانة مثالُها لا مطعمٌ.
        OutlinedTextField(
            value = request,
            // **وبحدّ المحرّك** — انظر `TextLimits`.
            onValueChange = { request = TextLimits.fit(it, TextLimits.CUSTOM_REQUEST) },
            label = { Text(stringResource(R.string.cst_what)) },
            supportingText = {
                Text(
                    stringResource(
                        when {
                            sending -> R.string.cst_what_hint_amanah_send
                            mode == "amanah" -> R.string.cst_what_hint_amanah
                            else -> R.string.cst_what_hint
                        },
                    ),
                    color = Rahal.colors.inkMuted,
                    style = Rahal.type.caption,
                    modifier = Modifier.padding(top = Rahal.space.xs),
                )
            },
            minLines = 3,
            modifier = Modifier.fillMaxWidth(),
        )

        // **وصورةُ القائمة أو الغرض** (قرارُ المالك ٢٠٢٦-١١-١١) — للمشتريات، اختياريّة، لحدّ ثلاث،
        // **وتغني عن الكتابة.**
        // **شِيلت «إضافة صورة»** (قرارُ المالك ٢٠٢٦-١١-١٣: «بالدردشة اصلا يقدر يبعث صورة… الناس مارح تفهم
        // ليش اضافة الصورة»). والخادمُ يبقى يقبل `photo_ids` للنسخ القديمة.


        // ══════════════════════════════════════════════════════════════
        // **والعنوانُ من حسابه لا من حقلٍ يُملأ كلَّ مرّة**
        // ══════════════════════════════════════════════════════════════
        //
        // (طلبُ المالك ٢٠٢٦-٠٨-١٨: «يعمل بنفس الدور لزرّ إضافة عنوان —
        //  إمّا يختار عنوانَه الافتراضيَّ أو يضيف عنواناً جديداً».)
        //
        // **وكان حقلَ نصٍّ ونقطةً على خريطة** — يكتب عنوانَه في كلّ
        // طلبٍ من جديد ويلتقط نقطتَه من جديد.
        //
        // **وبلا نقطةٍ لا يُرسَل الطلب**: عنوانٌ بإحداثيٍّ صفر نقطةٌ في
        // المحيط الأطلسيّ، **تُرسل سائقاً إلى لا مكان.** والعنوانُ
        // المحفوظُ يحمل نقطتَه معه.
        Spacer(Modifier.height(Rahal.space.md))
        // **والعنوانُ بيقول شو دورو** (٢٠٢٦-١١-١٩) — بـ«أبعت» منّو بياخدها الكابتن، وبـ«أستقبل» لعندو بيوصّلها.
        if (mode == "amanah" && amanahDir.isNotEmpty()) {
            Text(
                stringResource(if (sending) R.string.cst_addr_is_pickup else R.string.cst_addr_is_dropoff),
                color = Rahal.colors.inkMuted,
                style = Rahal.type.caption,
            )
            Spacer(Modifier.height(Rahal.space.xs))
        }
        AddressCard(address, onOpenAddresses)

        // ══════════════════════════════════════════════════════════════
        // **صاحبُ الأمانة ورقمُه، و«اطلب الموقع منه»** (قرارُ المالك ٢٠٢٦-١٠-٣٠)
        // ══════════════════════════════════════════════════════════════
        //
        // **كـ«إحضار» المتجر تماماً**: يصل صاحبَ الأمانة رابطُ «أرسل موقعي» بالواتساب،
        // **ونقطتُه تصير نقطةَ الاستلام** فيراها السائقُ على خريطته — قبل الإرسال أو بعده.
        // **وإن لم يرسله** يتّصل به السائقُ من رقمه.
        if (mode == "amanah") {
            Spacer(Modifier.height(Rahal.space.md))
            OutlinedTextField(
                value = holderName,
                onValueChange = { holderName = TextLimits.fit(it, 80) },
                label = { Text(stringResource(if (sending) R.string.cst_recipient_name else R.string.cst_holder_name)) },
                singleLine = true,
                enabled = !vm.busy,
                modifier = Modifier.fillMaxWidth(),
            )
            Spacer(Modifier.height(Rahal.space.sm))
            OutlinedTextField(
                value = holderPhone,
                onValueChange = { v ->
                    holderPhone = v.filter { it.isDigit() || it == '+' || it == ' ' }.take(20)
                    // **ورقمٌ تبدّل يُسقط طلبَ الموقع القديم** — كان لرقمٍ آخر.
                    vm.phoneChanged(holderPhone)
                },
                label = { Text(stringResource(R.string.cst_holder_phone)) },
                singleLine = true,
                // **الرقمُ يُكتب من اليسار** — فلا ينقلب «+963» في سطرٍ عربيّ.
                textStyle = androidx.compose.material3.LocalTextStyle.current.copy(
                    textDirection = androidx.compose.ui.text.style.TextDirection.Ltr,
                ),
                enabled = !vm.busy,
                keyboardOptions = androidx.compose.foundation.text.KeyboardOptions(
                    keyboardType = androidx.compose.ui.text.input.KeyboardType.Phone,
                ),
                modifier = Modifier.fillMaxWidth(),
            )
            Spacer(Modifier.height(Rahal.space.sm))
            HolderAskCard(vm, holderPhone)
        }

        Spacer(Modifier.height(Rahal.space.md))
        OutlinedTextField(
            value = notes,
            onValueChange = { notes = TextLimits.fit(it, TextLimits.ORDER_NOTES) },
            label = { Text(stringResource(R.string.cst_notes)) },
            modifier = Modifier.fillMaxWidth(),
        )

        // ══════════════════════════════════════════════════════════════
        // **تكلفةُ الطلب وطريقةُ الدفع تُحدَّدان لاحقاً** (Batch 2c)
        // ══════════════════════════════════════════════════════════════
        //
        // **أجرةُ التوصيل**: إن حدّدتها المنصةُ عُرضت فوراً، وإلّا قيل إنّها
        // تُحدَّد بعد قبول السائق. **والإجماليُّ مجهولٌ حتّى تُعرَف قيمةُ
        // المشتريات.** **وطريقةُ الدفع تُختار عند تأكيد العرض لا الآن.**
        // **والأجرةُ بطاقةٌ برقمٍ واضح** (تدقيقُ التصميم ٢٠٢٦-١٠-٢٧) — لا ثلاثةُ أسطرٍ رماديّة.
        Spacer(Modifier.height(Rahal.space.md))
        // **بلا ظلٍّ (تدقيق D9)**: بطاقةُ الأجرة خبرٌ لا زرّ — أرضٌ هادئةٌ وحدٌّ رفيع.
        com.rahalgo.ui.RahalCard(variant = com.rahalgo.ui.CardVariant.Plain) {
        if (zoneFee?.adminDefined ?: Serving.customFeeAdminDefined) {
            val fee = zoneFee?.takeIf { it.adminDefined }?.fee ?: Serving.customFeeFor(mode)
            // **وعرضُ التوصيل المجاني يُسقطها** (٢٠٢٦-١٠-٢٦) — مشطوبةً وسطرُ العرض تحتها.
            val waive = com.rahalgo.customer.FreeOffer.state.waiveFor(mode, fee)
            Text(
                stringResource(R.string.ord_fee_value, money(fee)),
                color = if (waive > 0) Rahal.colors.inkMuted else Rahal.colors.ink,
                textDecoration = if (waive > 0) androidx.compose.ui.text.style.TextDecoration.LineThrough else null,
                fontWeight = if (waive > 0) null else androidx.compose.ui.text.font.FontWeight.Bold,
                style = if (waive > 0) Rahal.type.body else Rahal.type.sectionTitle,
            )
            if (waive > 0) {
                // **والإعفاءُ الجزئيُّ لا يُقال «مجانية»** — سقفُ العرض أقلُّ من الأجرة.
                Text(
                    if (waive >= fee) stringResource(R.string.free_custom)
                    else stringResource(R.string.ord_fee_value, money(fee - waive)),
                    color = Rahal.colors.success,
                    fontWeight = androidx.compose.ui.text.font.FontWeight.Bold,
                    style = Rahal.type.sectionTitle,
                )
                com.rahalgo.customer.freeUntilText(com.rahalgo.customer.FreeOffer.state.endsAt)?.let {
                    Text(it, color = Rahal.colors.inkMuted, style = Rahal.type.caption)
                }
            }
            // **ولا سطرَ تحت الأجرة** (قرارُ المالك ٢٠٢٦-١٠-٣٠) — لا «الإجمالي… أجرة التوصيل
            // فقط» للأمانة ولا «يُعرف بعد تحديد قيمة المشتريات» للمشتريات: «أجرة التوصيل: X» تكفي.
        } else {
            Text(
                stringResource(R.string.cst_fee_on_deal),
                color = Rahal.colors.ink,
                style = Rahal.type.body,
            )
            // **والعرضُ يُقال ولو كانت الأجرةُ عند السائق** — بصيغةٍ صادقة: يُحجز وقتَ
            // تحديد السعر لا الآن (تدقيقُ المنطق ٢٠٢٦-١٠-٢٧).
            if (com.rahalgo.customer.FreeOffer.state.customOn(mode)) {
                Spacer(Modifier.height(Rahal.space.xs))
                Text(
                    stringResource(R.string.free_custom_pending),
                    color = Rahal.colors.success,
                    fontWeight = androidx.compose.ui.text.font.FontWeight.Bold,
                    style = Rahal.type.caption,
                )
            }
        }
        }
        // ══════════════════════════════════════════════════════════════
        // **وسببُ الرفض يبقى تحت الزرّ — لا ومضةٌ تختفي** (فحصُ القبول ٢٠٢٦-١٠-٠٣)
        // ══════════════════════════════════════════════════════════════
        //
        // **أوقف المكتبُ المنصّةَ مؤقّتاً فضغط «أرسل الطلب» ولم يرَ سبباً** —
        // كانت `Flash` وحدَها تقوله ثانيتين. **ومن لم يقرأ السببَ أعاد
        // الضغطَ ثمّ خرج.** فيبقى حتّى يُرسَل من جديد — **والنصُّ نصُّ
        // المحرّك** (`apiError`: الإيقافُ ورسالتُه وموعدُ العودة، والدوام،
        // والإطلاق، والتغطية).
        if (vm.error.isNotEmpty()) {
            Spacer(Modifier.height(Rahal.space.md))
            com.rahalgo.ui.Note(vm.error, Rahal.colors.danger)
        }

        Spacer(Modifier.height(Rahal.space.lg))
    }

    // ══════════════════════════════════════════════════════════════════
    // **الشريطُ الثابت — ما ينقص سطرٌ فوق الزرّ** (بشكل شريط السلّة)
    // ══════════════════════════════════════════════════════════════════
    //
    // **ويُقال ما ينقص قبل أن يُضغط** — لا زرٌّ معطّلٌ بلا سبب:
    // **من رأى زرّاً لا يعمل ولا يعرف لماذا أغلق التطبيق.**
    val why = when {
        address == null -> stringResource(R.string.cst_need_point)
        needHolder -> stringResource(R.string.cst_missing, missing.joinToString("، "))
        else -> ""
    }
    androidx.compose.foundation.layout.Column(
        Modifier
            .fillMaxWidth()
            .shadow(Rahal.elevation.raised, clip = false)
            .background(Rahal.colors.canvas)
            .padding(horizontal = Rahal.space.gutter, vertical = Rahal.space.md),
    ) {
        if (why.isNotEmpty()) {
            Text(
                text = why,
                color = Rahal.colors.inkMuted,
                style = Rahal.type.caption,
            )
            Spacer(Modifier.height(Rahal.space.sm))
        }
        RahalButton(
            onClick = {
                address?.let {
                    // **بلا اختيار دفعٍ من الزبون** — المحرّكُ يستعمل نقداً
                    // افتراضاً آمناً، والاختيارُ الحقيقيُّ عند تأكيد العرض.
                    vm.send(
                        request.trim(), it.text, it.lat, it.lng, notes.trim(), "cash", mode,
                        holderName.trim().takeIf { mode == "amanah" },
                        holderPhone.trim().takeIf { mode == "amanah" },
                        amanahDir.takeIf { mode == "amanah" && it.isNotEmpty() },
                    )
                }
            },
            // **والإغلاقُ يُطفئ الزرَّ والسببُ فوقُ مكتوب** — لا يُرَدّ بعد الكتابة.
            enabled = !vm.busy && !vm.uploadingPhoto &&
                (request.isNotBlank() || (mode != "amanah" && vm.photos.isNotEmpty())) &&
                address != null && !needHolder &&
                Serving.available && Serving.customOrdersOpen,
            modifier = Modifier.fillMaxWidth(),
        ) {
            if (vm.busy) {
                CircularProgressIndicator(Modifier.size(Rahal.icon.sm), strokeWidth = Rahal.stroke.focus)
            } else {
                Text(stringResource(R.string.cst_send))
            }
        }
    }
    }
}

class CustomViewModel(app: Application) : AndroidViewModel(app) {

    /** **مسوّدةُ الطلب الخاصّ** — تبقى وإن خرجت الشاشةُ لاختيار عنوان (٢٠٢٦-١٠-١٩). */
    var draftRequest by mutableStateOf("")
    var draftNotes by mutableStateOf("")
    var draftMode by mutableStateOf("purchase")
    var draftHolderName by mutableStateOf("")
    var draftHolderPhone by mutableStateOf("")
    /**
     * **«بدّي أبعت أمانة» أم «بدّي أستقبل أمانة»** (قرارُ المالك ٢٠٢٦-١١-١٩) — `send` · `receive`، **وفارغٌ:
     * لسا ما اختار** — والإرسالُ ممنوعٌ حتّى يختار، «مشان نعرف صح».
     */
    var draftAmanahDir by mutableStateOf("")

    private val api = CustomerApi(AppCore.get().api)

    /** **أجرةُ الطلب الخاصّ عند نقطة التسليم** — يرمي عند التعذّر فتبقى الأجرةُ العامّة. */
    suspend fun customFee(lat: Double, lng: Double, mode: String) = api.customFee(lat, lng, mode)

    // ══════════════════════════════════════════════════════════════════
    // **صورُ القائمة أو الغرض** (قرارُ المالك ٢٠٢٦-١١-١١) — ١ إلى ٣، اختياريّة
    // ══════════════════════════════════════════════════════════════════
    //
    // **تُرفع حين تُختار** (لا عند الإرسال) فيُرسَل معرّفاتُها وحدَها مع الطلب، **وتبقى مع المسوّدة**
    // إن خرجت الشاشةُ لاختيار عنوان. **والنصُّ لا يلزم إن وُجدت صورة.**
    val photos = androidx.compose.runtime.mutableStateListOf<com.rahalgo.shared.customer.CustomPhoto>()
    var uploadingPhoto by mutableStateOf(false)
        private set

    fun addPhoto(bytes: ByteArray) {
        if (uploadingPhoto || photos.size >= MAX_PHOTOS) return
        uploadingPhoto = true
        viewModelScope.launch {
            try {
                photos.add(api.uploadCustomPhoto("custom_" + System.currentTimeMillis() + ".jpg", bytes))
            } catch (e: Exception) {
                Flash.fail(apiError(getApplication(), e, mapOf("validation" to R.string.cst_photos_failed)))
            }
            uploadingPhoto = false
        }
    }

    fun removePhoto(id: String) {
        photos.removeAll { it.id == id }
    }

    // ══════════════════════════════════════════════════════════════════
    // **«اطلب الموقع منه»** (قرارُ المالك ٢٠٢٦-١٠-٣٠) — مرآةُ `DeliveryViewModel.askLocation`
    // ══════════════════════════════════════════════════════════════════
    //
    // يصل صاحبَ الأمانة بالواتساب رابطُ «أرسل موقعي»، **ويُسأل الخادمُ كلَّ أربع ثوانٍ**
    // حتّى تصل النقطة. **ويُرسَل رقمُ الطلب مع الأمانة** فتُربط به: وصلت قبلها؟ نقطةُ استلام.
    // وإلّا كُتبت حين تصل. **والسؤالُ يتوقّف بعد نصف ساعة** — والربطُ في الخادم باقٍ.
    var ask by mutableStateOf(HolderAsk.Idle)
        private set
    var askReq by mutableStateOf<com.rahalgo.shared.merchant.LocationRequest?>(null)
        private set
    var askError by mutableStateOf("")
        private set
    private var askPhone = ""
    private var askJob: kotlinx.coroutines.Job? = null

    fun askLocation(phone: String) {
        if (ask == HolderAsk.Sending) return
        askError = ""
        if (phone.count { it.isDigit() } < 9) {
            askError = getApplication<Application>().getString(R.string.cst_ask_need_phone)
            return
        }
        askJob?.cancel()
        ask = HolderAsk.Sending
        askJob = viewModelScope.launch {
            val req = try {
                api.requestHolderLocation(phone.trim())
            } catch (e: kotlinx.coroutines.CancellationException) {
                throw e
            } catch (e: Exception) {
                ask = HolderAsk.Idle
                askError = apiError(
                    getApplication(), e,
                    mapOf(
                        "location_request_too_soon" to R.string.cst_ask_too_soon,
                        "location_request_limit" to R.string.cst_ask_limit,
                    ),
                )
                return@launch
            }
            askReq = req
            askPhone = phone.trim()
            ask = HolderAsk.Waiting
            repeat(450) {
                kotlinx.coroutines.delay(4000)
                val st = runCatching { api.holderLocationRequest(req.id) }.getOrNull() ?: return@repeat
                if (st.status == "received") {
                    ask = HolderAsk.Received
                    return@launch
                }
                if (st.status == "expired") {
                    ask = HolderAsk.Expired
                    return@launch
                }
            }
        }
    }

    /** **رقمٌ تبدّل** — طلبُ الموقع كان للقديم فيُنسى. */
    fun phoneChanged(phone: String) {
        if (askReq != null && phone.trim() != askPhone) resetAsk()
    }

    fun resetAsk() {
        askJob?.cancel()
        ask = HolderAsk.Idle
        askReq = null
        askError = ""
        askPhone = ""
    }

    /** **رقمُ طلب الموقع الذي يُربط بالأمانة** — ما لم ينتهِ. */
    private fun linkedRequestId(): String? =
        askReq?.id?.takeIf { ask == HolderAsk.Waiting || ask == HolderAsk.Received }

    var busy by mutableStateOf(false)
        private set

    var error by mutableStateOf("")
        private set

    var done by mutableStateOf("")
        private set

    /**
     * **عدّادُ ما أُرسل** — **ترتفع قيمتُه مع كلّ نجاح.**
     *
     * **ولا رايةٌ تُرفع وتُخفَض**: من أرسل طلبين متتاليين لا تلتقط
     * الشاشةُ الثانيَ لأنّ الرايةَ مرفوعةٌ أصلا. **ورقمٌ يتصاعد يُلتقط
     * كلَّ مرّة.**
     */
    var sent by mutableStateOf(0)
        private set

    /**
     * ══════════════════════════════════════════════════════════════════
     * **مفتاحُ المحاولة — يبقى ما دامت لم تنجح**
     * ══════════════════════════════════════════════════════════════════
     *
     * (تدقيقُ الإطلاق ٢٠٢٦-٠٨-١٩ — BUG-001.)
     *
     * **والخطرُ ليس الضغطتين المتتاليتين** — تلك يمنعها `busy`.
     * **الخطرُ أن يُنشأ الطلبُ في الخادم ثمّ تنقطع الشبكةُ قبل الردّ**:
     * يرى «تعذّر» فيضغط ثانيةً — **فطلبان وسائقان وخصمان.**
     *
     * **فيُولَّد مرّةً ويبقى حتّى ينجح** — فإعادةُ المحاولة تحمله نفسَه
     * فيردّ الخادمُ الطلبَ الأوّلَ بعينه (`idempotency.go`).
     *
     * **ويُمحى بعد النجاح** — **ومفتاحٌ يبقى يجعل الطلبَ التالي يردّ
     * جوابَ الذي قبله.**
     */
    // **وصار على القرص لا في هذا النموذج** — انظر `Attempt.kt`.


    /** **يُطلب موضعُه الآن** — لا يُقرأ في الخفاء لحظةَ الإرسال. */
    fun locate() {
        com.rahalgo.customer.Here.refresh(getApplication())
    }

    /**
     * ══════════════════════════════════════════════════════════════════
     * **ونجاحُ الطلب يُفرِّغ النموذجَ ويأخذ صاحبَه إلى «طلباتي»**
     * ══════════════════════════════════════════════════════════════════
     *
     * (شكوى المالك ٢٠٢٦-٠٨-١٨: «بعد نجاح الطلب الخاصّ يجب أن يتفرّغ
     *  الفورمُ تلقائيّاً ثمّ ينتقل إلى قسم الطلبات ليعرف المستخدمُ أنّه
     *  نجح — وليس أن يبقى الفورمُ مفتوحاً والمعلوماتُ السابقةُ موجودةً
     *  فلا يفهم ماذا جرى».)
     *
     * **ونموذجٌ يبقى مملوءاً بعد الإرسال يُقرأ «لم يُرسَل»** — فيضغط
     * صاحبُه ثانيةً وثالثة، **فيصير الطلبُ الواحدُ ثلاثةً** ويخرج ثلاثةُ
     * سائقين إلى بابٍ واحد.
     *
     * **والنبضةُ تُبَثّ قبل الانتقال** — **و«طلباتي» تحمّل مرّةً في
     * عمرها**: من انتقل إليها بلا نبضةٍ رأى قائمةً لا طلبَ فيها،
     * **فأغلق التطبيقَ وفتحه ليرى طلبَه** (وهو ما وقع للمالك).
     */
    fun send(
        request: String,
        address: String,
        lat: Double,
        lng: Double,
        notes: String,
        payment: String,
        mode: String = "purchase",
        holderName: String? = null,
        holderPhone: String? = null,
        amanahDirection: String? = null,
    ) {
        if (busy || uploadingPhoto) return
        busy = true
        error = ""
        done = ""
        // **ولا يُولَّد إن كان قائماً** — محاولةٌ ثانيةٌ لطلبٍ واحد.
        //
        // **وخانةٌ تخصُّه** — **ومفتاحٌ واحدٌ للنوعين يجعل المخصَّصَ
        // يردّ جوابَ العاديّ.**
        val key = com.rahalgo.ui.Attempt.key(com.rahalgo.ui.Attempt.CUSTOM)
        viewModelScope.launch {
            try {
                val ref = api.createCustom(
                    NewCustom(
                        request, address, lat, lng, notes, payment, customMode = mode,
                        photoIds = photos.map { it.id }.takeIf { it.isNotEmpty() && mode != "amanah" },
                        holderName = holderName, holderPhone = holderPhone,
                        locationRequestId = if (mode == "amanah") linkedRequestId() else null,
                        amanahDirection = amanahDirection,
                    ),
                    attemptKey = key,
                )
                com.rahalgo.ui.Attempt.clear(com.rahalgo.ui.Attempt.CUSTOM)
                // **والرسالةُ تطفو فوق الشاشة** — انظر `Flash`.
                Flash.ok(
                    getApplication<Application>()
                        .getString(R.string.cst_done, ref.number.toString()),
                )
                // **والرقمُ نفسُه الذي يراه السائقُ والمكتبُ والمتجر.**
                photos.clear()
                sent += 1
                Refresh.bump()
            } catch (e: Exception) {
                // **وردُّ المحرّك حسمٌ** — **وانقطاعُ الشبكة ليس
                // حسماً**: **يُحمَل المفتاحُ نفسُه فلا يُنشأ ثانٍ.**
                if (com.rahalgo.ui.isDecided(e)) {
                    com.rahalgo.ui.Attempt.clear(com.rahalgo.ui.Attempt.CUSTOM)
                }
                // **ويبقى تحت الزرّ** — انظر الشاشة. **والومضةُ معه** لمن
                // نزل عن الزرّ في شاشةٍ طويلة.
                error = apiError(
                    getApplication(), e,
                    mapOf(
                        "amanah_holder_required" to R.string.cst_holder_required,
                        // **طلبُ موقعٍ رُبط بأمانةٍ قبلها** — يُطلب من جديد.
                        "location_request_invalid" to R.string.cst_ask_expired,
                    ),
                )
                if ((e as? com.rahalgo.shared.net.ApiClient.ApiException)?.body?.code == "location_request_invalid") resetAsk()
                Flash.fail(error)
            }
            busy = false
        }
    }

    /**
     * **تُؤخَذ إشارةُ الإرسال فتسقط** — انظر `LaunchedEffect(vm.sent)`.
     *
     * **وحدثٌ لا يُستهلَك يعيد نفسَه أبدا**: بقيت مرفوعةً فأُغلق قسمُ
     * الطلب الخاصّ بعد أوّل طلب.
     */
    fun consumeSent() {
        sent = 0
    }

    /** **يُنسى ما مضى** — حين يعود إلى الشاشة بعد نجاح. */
    fun clearDone() {
        done = ""
    }
}

/** **حالُ «اطلب الموقع منه»** — مرآةُ `AskState` في تطبيق المتجر. */
private const val MAX_PHOTOS = 3

/** **قسمُ صور القائمة** — مصغّراتٌ بزرّ إزالة، وزرُّ إضافةٍ حتّى ثلاث. */
@Composable
private fun PhotosSection(vm: CustomViewModel) {
    val pick = com.rahalgo.ui.rememberImagePicker { bytes -> vm.addPhoto(bytes) }
    val context = androidx.compose.ui.platform.LocalContext.current
    val media = { path: String? -> com.rahalgo.customer.Backend.of(context).media(path) }
    androidx.compose.foundation.layout.Column(Modifier.fillMaxWidth()) {
        Text(
            stringResource(R.string.cst_photos_title),
            color = Rahal.colors.ink,
            style = Rahal.type.label,
        )
        Text(
            stringResource(R.string.cst_photos_hint),
            color = Rahal.colors.inkMuted,
            style = Rahal.type.caption,
            modifier = Modifier.padding(top = Rahal.space.xs),
        )
        Spacer(Modifier.height(Rahal.space.sm))
        androidx.compose.foundation.layout.Row(
            horizontalArrangement = androidx.compose.foundation.layout.Arrangement.spacedBy(Rahal.space.sm),
            verticalAlignment = androidx.compose.ui.Alignment.CenterVertically,
        ) {
            vm.photos.forEach { p ->
                androidx.compose.foundation.layout.Box {
                    com.rahalgo.ui.RemoteImage(
                        url = media(p.thumbUrl.ifEmpty { p.url }),
                        name = "",
                        modifier = Modifier
                            .size(Rahal.size.thumb)
                            .clip(Rahal.shape.sm),
                    )
                    androidx.compose.material3.Icon(
                        painter = androidx.compose.ui.res.painterResource(com.rahalgo.ui.R.drawable.ic_close),
                        contentDescription = stringResource(R.string.cst_photos_remove),
                        tint = Rahal.colors.onBrand,
                        modifier = Modifier
                            .align(androidx.compose.ui.Alignment.TopEnd)
                            .size(Rahal.icon.md)
                            .clip(Rahal.shape.pill)
                            .background(Rahal.colors.ink.copy(alpha = 0.6f))
                            .clickable { vm.removePhoto(p.id) }
                            .padding(Rahal.space.xs),
                    )
                }
            }
            if (vm.uploadingPhoto) {
                CircularProgressIndicator(Modifier.size(Rahal.icon.md), strokeWidth = Rahal.stroke.focus)
            } else if (vm.photos.size < MAX_PHOTOS) {
                com.rahalgo.ui.RahalOutlineButton(onClick = pick) { Text(stringResource(R.string.cst_photos_add)) }
            }
        }
    }
}

enum class HolderAsk { Idle, Sending, Waiting, Received, Expired }

/**
 * **«اطلب الموقع منه»** (قرارُ المالك ٢٠٢٦-١٠-٣٠) — زرٌّ وحالُه تحته، كبطاقة المتجر:
 * يُرسَل · ينتظر (ومشاركةُ الرابط بالواتساب إن لم تصل الرسالة) · **«وصلنا موقعه ✓»** · انتهى.
 */
@Composable
private fun HolderAskCard(vm: CustomViewModel, phone: String) {
    val uri = androidx.compose.ui.platform.LocalUriHandler.current
    val waiting = vm.ask == HolderAsk.Sending || vm.ask == HolderAsk.Waiting
    if (vm.ask != HolderAsk.Received) {
        com.rahalgo.ui.RahalOutlineButton(
            onClick = { vm.askLocation(phone) },
            enabled = !vm.busy && !waiting,
            modifier = Modifier.fillMaxWidth(),
        ) {
            Text(
                stringResource(if (vm.ask == HolderAsk.Sending) R.string.cst_ask_sending else R.string.cst_ask_loc),
                fontWeight = androidx.compose.ui.text.font.FontWeight.Bold,
            )
        }
    }
    val req = vm.askReq
    when {
        vm.ask == HolderAsk.Waiting && req != null -> {
            Spacer(Modifier.height(Rahal.space.xs))
            Text(
                stringResource(if (req.whatsappSent) R.string.cst_ask_waiting else R.string.cst_ask_not_sent),
                color = Rahal.colors.inkMuted,
                style = Rahal.type.caption,
            )
            // **ولم تصل الرسالة** (البوتُ غيرُ مقترن) — يشارك الرابطَ بنفسه بلمسة.
            if (!req.whatsappSent && req.waUrl.isNotEmpty()) {
                com.rahalgo.ui.RahalTextButton(onClick = { runCatching { uri.openUri(req.waUrl) } }) {
                    Text(stringResource(R.string.cst_ask_share), fontWeight = androidx.compose.ui.text.font.FontWeight.Bold)
                }
            }
        }
        vm.ask == HolderAsk.Received -> Text(
            stringResource(R.string.cst_ask_received),
            color = Rahal.colors.success,
            fontWeight = androidx.compose.ui.text.font.FontWeight.Bold,
            style = Rahal.type.body,
        )
        vm.ask == HolderAsk.Expired -> Text(
            stringResource(R.string.cst_ask_expired),
            color = Rahal.colors.inkMuted,
            style = Rahal.type.caption,
        )
        vm.ask == HolderAsk.Idle && vm.askError.isEmpty() -> Text(
            stringResource(R.string.cst_ask_hint),
            color = Rahal.colors.inkMuted,
            style = Rahal.type.caption,
        )
    }
    if (vm.askError.isNotEmpty()) {
        Spacer(Modifier.height(Rahal.space.xs))
        com.rahalgo.ui.Note(vm.askError, Rahal.colors.danger)
    }
}
