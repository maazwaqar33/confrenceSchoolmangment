package org.classroomstudio.feasibility

import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.assertIsNotEnabled
import androidx.compose.ui.test.junit4.createAndroidComposeRule
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import org.junit.Rule
import org.junit.Test

class DeviceStatusActivityTest {
    @get:Rule val compose = createAndroidComposeRule<ProbeActivity>()

    @Test
    fun checkInsStartOffAndRequireADeviceCredential() {
        compose.onNodeWithText("Device status lab").performClick()
        compose.onNodeWithText("Check-ins are off.").assertIsDisplayed()
        compose.onNodeWithText("Start check-ins").assertIsNotEnabled()
    }
}
