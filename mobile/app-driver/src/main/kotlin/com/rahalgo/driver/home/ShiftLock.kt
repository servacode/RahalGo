package com.rahalgo.driver.home

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.window.DialogProperties
import com.rahalgo.design.Rahal
import com.rahalgo.driver.R
import com.rahalgo.shared.model.ShiftCloseRequest
import com.rahalgo.ui.DialogDismissButton
import com.rahalgo.ui.RahalButton
import java.time.Instant
import java.time.OffsetDateTime
import java.time.ZoneId
import java.time.format.DateTimeFormatter

/**
 * ══════════════════════════════════════════════════════════════════════
 * **الدوام ما بيتسكّر قبل نهاية دوام المنصّة** (قرارُ المالك ٢٠٢٦-١٢-٠١)
 * ══════════════════════════════════════════════════════════════════════
 *
 * **والمنعُ في المحرّك** (`409 shift_locked`) — الشاشةُ تشرح وترسل طلبَ الظرف للإدارة، **ولا تقرّر.**
 * **والخروجُ من التطبيق يمرّ بالنافذة نفسِها**: لا يخرج والدوامُ مقفول.
 */
data class ShiftLockAsk(
    /** نهايةُ دوام المنصّة (`RFC3339`) — وفارغٌ إن لم يقلها المحرّك. */
    val until: String? = null,
    /** **طلبُه المعلّق** — وفارغٌ فيُعرض نموذجُ الطلب. */
    val request: ShiftCloseRequest? = null,
    val busy: Boolean = false,
    val error: String = "",
)

data class ShiftLockActions(
    val send: (reason: String) -> Unit,
    val cancelRequest: () -> Unit,
    val dismiss: () -> Unit,
)

/** **ساعةُ النهاية بتوقيت دمشق** `HH:mm` — وفارغٌ إن لم يُفهم الوقت. */
fun shiftLockTime(iso: String?): String? {
    val at = parseInstant(iso) ?: return null
    return DateTimeFormatter.ofPattern("HH:mm").format(at.atZone(ZoneId.of("Asia/Damascus")))
}

/** **أما زال مقفولاً؟** — النهايةُ في المستقبل. وغيابُها لا قفل. */
fun shiftStillLocked(iso: String?): Boolean = parseInstant(iso)?.isAfter(Instant.now()) == true

private fun parseInstant(iso: String?): Instant? {
    if (iso.isNullOrBlank()) return null
    return runCatching { Instant.parse(iso) }.getOrNull()
        ?: runCatching { OffsetDateTime.parse(iso).toInstant() }.getOrNull()
}

@Composable
fun ShiftLockDialog(ask: ShiftLockAsk, actions: ShiftLockActions) {
    val pending = ask.request?.takeIf { it.pending }
    if (pending != null) {
        com.rahalgo.ui.RahalDialog(
            onDismissRequest = { if (!ask.busy) actions.dismiss() },
            title = { Text(stringResource(R.string.slock_pending_title)) },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(Rahal.space.md)) {
                    Text(stringResource(R.string.slock_pending, pending.reason))
                    if (ask.error.isNotEmpty()) Text(ask.error, color = Rahal.colors.danger)
                }
            },
            confirmButton = {
                RahalButton(onClick = actions.cancelRequest, enabled = !ask.busy) {
                    Text(stringResource(R.string.slock_cancel_request))
                }
            },
            dismissButton = {
                DialogDismissButton(onClick = actions.dismiss, enabled = !ask.busy) {
                    Text(stringResource(R.string.slock_back))
                }
            },
        )
        return
    }
    var reason by remember { mutableStateOf("") }
    val hour = shiftLockTime(ask.until)
    com.rahalgo.ui.RahalDialog(
        onDismissRequest = { if (!ask.busy) actions.dismiss() },
        properties = DialogProperties(dismissOnClickOutside = false),
        title = { Text(stringResource(R.string.slock_title)) },
        text = {
            Column(
                Modifier.fillMaxWidth().verticalScroll(rememberScrollState()),
                verticalArrangement = Arrangement.spacedBy(Rahal.space.md),
            ) {
                Text(
                    if (hour != null) stringResource(R.string.slock_text, hour)
                    else stringResource(R.string.slock_text_nohour),
                )
                Text(stringResource(R.string.slock_hint), color = Rahal.colors.inkMuted)
                OutlinedTextField(
                    value = reason,
                    onValueChange = { if (it.length <= 500) reason = it },
                    label = { Text(stringResource(R.string.slock_reason_label)) },
                    enabled = !ask.busy,
                    minLines = 2,
                    modifier = Modifier.fillMaxWidth(),
                )
                if (ask.error.isNotEmpty()) Text(ask.error, color = Rahal.colors.danger)
            }
        },
        confirmButton = {
            RahalButton(onClick = { actions.send(reason) }, enabled = !ask.busy) {
                Text(stringResource(R.string.slock_send))
            }
        },
        dismissButton = {
            DialogDismissButton(onClick = actions.dismiss, enabled = !ask.busy) {
                Text(stringResource(R.string.slock_back))
            }
        },
    )
}
