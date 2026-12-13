package org.classroomstudio.feasibility

import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.assertIsNotEnabled
import androidx.compose.ui.test.junit4.createAndroidComposeRule
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import org.junit.Rule
import org.junit.Test

class QuizActivityTest {
    @get:Rule val compose = createAndroidComposeRule<ProbeActivity>()

    @Test
    fun quizLabRequiresStudentCredentials() {
        compose.onNodeWithText("Quiz lab").performClick()
        compose.onNodeWithText("Quizzes").assertIsDisplayed()
        compose.onNodeWithText("Offline").assertIsDisplayed()
        compose.onNodeWithText("Open quizzes").assertIsNotEnabled()
    }
}
