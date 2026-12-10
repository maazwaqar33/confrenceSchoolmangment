package org.classroomstudio.feasibility

import androidx.compose.ui.test.assertIsNotEnabled
import androidx.compose.ui.test.junit4.createAndroidComposeRule
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performTextReplacement
import org.junit.Rule
import org.junit.Test

class ProbeActivityTest {
    @get:Rule
    val compose = createAndroidComposeRule<ProbeActivity>()

    @Test
    fun captureStartsDisabledAndInsecureAddressIsRejected() {
        compose.onNodeWithText("Offline · Screen sharing off").assertExists()
        compose.onNodeWithText("Share screen").assertIsNotEnabled()
        compose.onNodeWithText("Join room").assertIsNotEnabled()

        compose.onNodeWithText("wss://10.0.2.2:8443").performTextReplacement("ws://127.0.0.1:8443")
        compose.onNodeWithText("Room token").performTextReplacement("synthetic-test-token")
        compose.onNodeWithText("Join room").performClick()

        compose.onNodeWithText("Enter a secure local address starting with wss://.").assertExists()
        compose.onNodeWithText("Share screen").assertIsNotEnabled()
    }
}
