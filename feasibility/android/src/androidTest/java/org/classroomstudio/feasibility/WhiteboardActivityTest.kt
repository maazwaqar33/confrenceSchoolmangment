package org.classroomstudio.feasibility

import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.assertIsNotEnabled
import androidx.compose.ui.test.junit4.createAndroidComposeRule
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import org.junit.Rule
import org.junit.Test

class WhiteboardActivityTest {
    @get:Rule val compose = createAndroidComposeRule<ProbeActivity>()

    @Test
    fun opensOfflineAndRequiresClassroomCredentials() {
        compose.onNodeWithText("Whiteboard lab").performClick()
        compose.onNodeWithText("Whiteboard").assertIsDisplayed()
        compose.onNodeWithText("Offline").assertIsDisplayed()
        compose.onNodeWithText("Open whiteboard").assertIsNotEnabled()
    }
}
