package com.rahalgo.driver.trip

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextAlign
import com.rahalgo.driver.R
import com.rahalgo.shared.driver.CommissionAnswer
import com.rahalgo.shared.model.CommissionAsk
import com.rahalgo.design.Rahal
import com.rahalgo.ui.RahalButton
import com.rahalgo.ui.amountInput
import com.rahalgo.ui.amountText
import com.rahalgo.ui.isUsd
import com.rahalgo.ui.RahalOutlineButton

/** خطواتُ النافذة: السؤال، ثمّ «ليش لا»، ثمّ كتابةُ المبلغ. */
private enum class AskStep { ASK, WHY, AMOUNT }

/** **المكتوبُ بالوحدة الصغرى** — سنتاتٌ للدولار وليراتٌ كما هي؛ و`null` لغير الصالح. */
internal fun commissionUnits(text: String, currency: String): Long? {
    val v = text.toDoubleOrNull()?.takeIf { it > 0 } ?: return null
    return if (isUsd(currency)) Math.round(v * 100) else Math.round(v)
}

/**
 * **سؤالُ العمولة عند الاستلام** (قرارُ المالك ٢٠٢٦-١٢-٠٢).
 *
 *	متجرٌ تابع   «نقّصت X؟» ← نعم · أقل (يكتب كم) · لا ← المتجر رفض / نسيت
 *	غيرُ تابع    «أخدت عمولة؟» ← نعم (يكتب كم) · لا
 */
@Composable
internal fun CommissionAskDialog(
    ask: CommissionAsk,
    onAnswer: (CommissionAnswer) -> Unit,
    onDismiss: () -> Unit,
) {
    val partner = ask.kind == "partner"
    var step by remember { mutableStateOf(AskStep.ASK) }
    var text by remember { mutableStateOf("") }
    val units = commissionUnits(text, ask.currency)
    val limit = if (partner) ask.amount else ask.max
    val store = ask.merchantName.ifBlank { stringResource(R.string.comm_ask_store) }
    com.rahalgo.ui.RahalDialog(
        onDismissRequest = onDismiss,
        title = { Text(stringResource(R.string.comm_ask_title), fontWeight = FontWeight.Bold) },
        text = {
            Column(Modifier.fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(Rahal.space.sm)) {
                Text(
                    when {
                        step == AskStep.WHY -> stringResource(R.string.comm_ask_why)
                        step == AskStep.AMOUNT -> stringResource(R.string.comm_ask_how_much, store)
                        partner -> stringResource(R.string.comm_ask_partner, amountText(ask.amount, ask.currency), store)
                        else -> stringResource(R.string.comm_ask_other, store)
                    },
                    style = Rahal.type.body,
                    textAlign = TextAlign.Center,
                    modifier = Modifier.fillMaxWidth(),
                )
                Spacer(Modifier.height(Rahal.space.xs))
                when (step) {
                    AskStep.ASK -> {
                        Choice(R.string.comm_ask_yes) {
                            if (partner) onAnswer(CommissionAnswer("full")) else step = AskStep.AMOUNT
                        }
                        if (partner) Choice(R.string.comm_ask_less, outline = true) { step = AskStep.AMOUNT }
                        Choice(R.string.comm_ask_no, outline = true) {
                            if (partner) step = AskStep.WHY else onAnswer(CommissionAnswer("other_no"))
                        }
                    }
                    AskStep.WHY -> {
                        Choice(R.string.comm_ask_refused, outline = true) { onAnswer(CommissionAnswer("refused")) }
                        Choice(R.string.comm_ask_forgot, outline = true) { onAnswer(CommissionAnswer("forgot")) }
                        Text(
                            stringResource(R.string.comm_ask_forgot_note),
                            style = Rahal.type.meta,
                            color = Rahal.colors.inkMuted,
                        )
                    }
                    AskStep.AMOUNT -> {
                        OutlinedTextField(
                            value = text,
                            onValueChange = { text = amountInput(it, ask.currency) },
                            singleLine = true,
                            textStyle = Rahal.type.headline.copy(textAlign = TextAlign.Center, fontWeight = FontWeight.Bold),
                            suffix = {
                                Text(stringResource(if (isUsd(ask.currency)) R.string.currency_usd_short else R.string.currency_short))
                            },
                            isError = units != null && units > limit,
                            supportingText = if (units != null && units > limit) {
                                { Text(stringResource(R.string.comm_ask_too_much, amountText(limit, ask.currency))) }
                            } else {
                                null
                            },
                            keyboardOptions = KeyboardOptions(
                                keyboardType = if (isUsd(ask.currency)) KeyboardType.Decimal else KeyboardType.Number,
                            ),
                            modifier = Modifier.fillMaxWidth(),
                        )
                        RahalButton(
                            onClick = { units?.let { onAnswer(CommissionAnswer(if (partner) "partial" else "other_yes", it)) } },
                            enabled = units != null && units <= limit,
                            modifier = Modifier.fillMaxWidth(),
                        ) { Text(stringResource(R.string.comm_ask_save), style = Rahal.type.button) }
                    }
                }
            }
        },
        confirmButton = {},
        dismissButton = {
            RahalOutlineButton(
                onClick = { if (step == AskStep.ASK) onDismiss() else step = AskStep.ASK },
                modifier = Modifier.fillMaxWidth(),
                compact = true,
            ) { Text(stringResource(R.string.act_back), style = Rahal.type.button) }
        },
    )
}

@Composable
private fun Choice(label: Int, outline: Boolean = false, onClick: () -> Unit) {
    if (outline) {
        RahalOutlineButton(onClick = onClick, modifier = Modifier.fillMaxWidth()) {
            Text(stringResource(label), style = Rahal.type.button)
        }
    } else {
        RahalButton(onClick = onClick, modifier = Modifier.fillMaxWidth()) {
            Text(stringResource(label), style = Rahal.type.button)
        }
    }
}
