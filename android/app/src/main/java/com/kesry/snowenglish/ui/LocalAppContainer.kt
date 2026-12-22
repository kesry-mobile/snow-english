package com.kesry.snowenglish.ui

import androidx.compose.runtime.Composable
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.lifecycle.viewmodel.initializer
import androidx.lifecycle.viewmodel.viewModelFactory
import com.kesry.snowenglish.di.AppContainer

/** 手动依赖注入：通过 CompositionLocal 向下提供 AppContainer。 */
val LocalAppContainer = staticCompositionLocalOf<AppContainer> {
    error("AppContainer 未提供")
}

/** 创建依赖 AppContainer 的 ViewModel 的便捷方法。 */
@Composable
inline fun <reified T : ViewModel> containerViewModel(
    key: String? = null,
    crossinline create: (AppContainer) -> T,
): T {
    val container = LocalAppContainer.current
    return viewModel(
        key = key,
        factory = viewModelFactory {
            initializer { create(container) }
        },
    )
}
