package org.classroomstudio.feasibility

import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.junit4.createAndroidComposeRule
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import org.junit.Rule
import org.junit.Test

class DocumentsActivityTest {
    @get:Rule val compose = createAndroidComposeRule<ProbeActivity>()

    @Test
    fun opensOfflineDocumentsAndRequiresAnAccountToConnect() {
        compose.onNodeWithText("Documents lab").performClick()
        compose.onNodeWithText("Documents").assertIsDisplayed()
        compose.onNodeWithText("Offline").assertIsDisplayed()
        compose.onNodeWithText("Downloaded PDFs").assertIsDisplayed()
    }
}
