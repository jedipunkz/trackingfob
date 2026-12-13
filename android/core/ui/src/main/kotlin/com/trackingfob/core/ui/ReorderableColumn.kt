package com.trackingfob.core.ui

import androidx.compose.foundation.gestures.detectDragGestures
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.zIndex

/**
 * A column whose rows can be reordered by dragging a handle (left menu edit mode,
 * design 5.3.1). [onMove] is called while dragging so the caller can update its list;
 * [onDragEnd] is called once when the finger is lifted (send the final order to the server).
 */
@Composable
fun <T> ReorderableColumn(
    items: List<T>,
    key: (T) -> Any,
    onMove: (from: Int, to: Int) -> Unit,
    onDragEnd: () -> Unit,
    modifier: Modifier = Modifier,
    itemContent: @Composable (item: T, dragHandle: Modifier, isDragging: Boolean) -> Unit,
) {
    val heights = remember { mutableStateMapOf<Any, Int>() }
    var draggingKey by remember { mutableStateOf<Any?>(null) }
    var offset by remember { mutableFloatStateOf(0f) }
    val currentItems by rememberUpdatedState(items)
    val currentOnMove by rememberUpdatedState(onMove)
    val currentOnDragEnd by rememberUpdatedState(onDragEnd)

    Column(modifier) {
        items.forEach { item ->
            val itemKey = key(item)
            key(itemKey) {
                val dragging = draggingKey == itemKey
                val handle = Modifier.pointerInput(itemKey) {
                    detectDragGestures(
                        onDragStart = {
                            draggingKey = itemKey
                            offset = 0f
                        },
                        onDragEnd = {
                            draggingKey = null
                            offset = 0f
                            currentOnDragEnd()
                        },
                        onDragCancel = {
                            draggingKey = null
                            offset = 0f
                            currentOnDragEnd()
                        },
                        onDrag = { change, amount ->
                            change.consume()
                            offset += amount.y
                            val list = currentItems
                            val index = list.indexOfFirst { key(it) == itemKey }
                            if (index < 0) return@detectDragGestures
                            if (offset > 0 && index < list.lastIndex) {
                                val next = heights[key(list[index + 1])] ?: return@detectDragGestures
                                if (offset > next / 2f) {
                                    currentOnMove(index, index + 1)
                                    offset -= next
                                }
                            } else if (offset < 0 && index > 0) {
                                val previous = heights[key(list[index - 1])] ?: return@detectDragGestures
                                if (-offset > previous / 2f) {
                                    currentOnMove(index, index - 1)
                                    offset += previous
                                }
                            }
                        },
                    )
                }
                Box(
                    Modifier
                        .onSizeChanged { heights[itemKey] = it.height }
                        .zIndex(if (dragging) 1f else 0f)
                        .graphicsLayer { translationY = if (dragging) offset else 0f },
                ) {
                    itemContent(item, handle, dragging)
                }
            }
        }
    }
}
