package org.classroomstudio.feasibility

import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.assertIsNotEnabled
import androidx.compose.ui.test.junit4.createAndroidComposeRule
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import org.junit.Rule
import org.junit.Test

class LiveViewActivityTest {
    @get:Rule val compose = createAndroidComposeRule<ProbeActivity>()

    @Test
    fun startsWithoutAnActiveCaptureOrDeviceCredential() {
        compose.onNodeWithText("Live view lab").performClick()
        compose.onNodeWithText("Live screen sharing is off.").assertIsDisplayed()
        compose.onNodeWithText("Wait for teacher request").assertIsNotEnabled()
    }
}
