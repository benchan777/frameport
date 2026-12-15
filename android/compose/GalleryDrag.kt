package app.frameport

import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.gestures.scrollBy
import androidx.compose.foundation.lazy.grid.LazyGridState
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.input.pointer.PointerEventPass
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

private fun LazyGridState.photoAt(point: Offset): Int? =
    layoutInfo.visibleItemsInfo.firstOrNull {
        val x = point.x - it.offset.x
        val y = point.y - it.offset.y
        x >= 0 && x < it.size.width && y >= 0 && y < it.size.height
    }?.key as? Int

// Watch movement before the scrollable grid. Leave taps, holds and vertical
// swipes to the normal Compose handlers until a sideways drag wins.
fun Modifier.selectAcross(album: Album, grid: LazyGridState): Modifier =
    pointerInput(album, album.page, album.enabled, album.format) {
        coroutineScope {
            awaitEachGesture {
                val down = awaitFirstDown(requireUnconsumed = false, pass = PointerEventPass.Initial)
                if (!album.enabled || album.selected.isEmpty()) return@awaitEachGesture
                val start = grid.photoAt(down.position) ?: return@awaitEachGesture
                if (album.tiles[start]?.photo != true) return@awaitEachGesture
                val initial = album.selected
                var point = down.position
                val edge = 36.dp.toPx()
                val step = 7.dp.toPx()
                fun update() {
                    val end = grid.photoAt(point) ?: return
                    album.selected = dragSelection(initial, start, end) { album.tiles[it]?.photo == true }
                }
                var scrolling: kotlinx.coroutines.Job? = null
                try {
                    while (true) {
                        val event = awaitPointerEvent(PointerEventPass.Initial)
                        val change = event.changes.singleOrNull() ?: break
                        if (change.id != down.id || change.isConsumed || !album.enabled) break
                        if (!change.pressed) {
                            if (scrolling != null) change.consume()
                            break
                        }
                        point = change.position
                        if (scrolling == null) {
                            val travel = point - down.position
                            if (travel.getDistance() < viewConfiguration.touchSlop) continue
                            if (!startsSelection(travel.x, travel.y) || album.selected != initial) break
                            album.beforeDrag = initial
                            album.ui.feedback("tick")
                            scrolling = launch {
                                while (true) {
                                    delay(16)
                                    val dy = when {
                                        point.y < edge -> -step
                                        point.y > grid.layoutInfo.viewportEndOffset - edge -> step
                                        else -> continue
                                    }
                                    if (grid.scrollBy(dy) != 0f) update()
                                }
                            }
                        }
                        change.consume()
                        update()
                    }
                } finally {
                    scrolling?.cancel()
                    album.beforeDrag = null
                }
            }
        }
    }
