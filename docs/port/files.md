# 逐文件清单

由 `go run ./internal/portcheck -write .local/ghostty` 生成，不要手改。代码行不含空行、注释和测试；依赖是它直接 import 的范围内文件。

| 来源文件 | 代码行 | 测试 | 已移植测试 | 状态 | Go 目标 | 说明 | 依赖 |
| --- | ---: | ---: | ---: | --- | --- | --- | --- |
| terminal/PageList.zig | 4977 | 324 | 315 | 已移植 | internal/pagelist/ | 不含只给调试用的 diagram | simd/main, terminal/color, terminal/compress, terminal/highlight, terminal/hyperlink, terminal/kitty, terminal/mem, terminal/page, terminal/point, terminal/size, terminal/style |
| terminal/Parser.zig | 282 | 26 | 26 | 已移植 | internal/parser/parser.go | 动作改为枚举，负载从解析器读取 | terminal/osc, terminal/parse_table |
| terminal/Screen.zig | 2275 | 237 | 235 | 已移植 | internal/screen/{screen,cursor,scroll,select}.go | 光标不缓存行和格指针 | terminal/PageList, terminal/Selection, terminal/StringMap, terminal/ansi, terminal/charsets, terminal/cursor, terminal/formatter, terminal/hyperlink, terminal/kitty, terminal/lib, terminal/osc, terminal/page, terminal/point, terminal/selection_codepoints, terminal/sgr, terminal/size, terminal/style, unicode/main |
| terminal/ScreenSet.zig | 73 | 2 | 2 | 已移植 | internal/screen/set.go |  | terminal/Screen, terminal/lib |
| terminal/Selection.zig | 354 | 20 | 20 | 已移植 | internal/screen/selection.go |  | terminal/PageList, terminal/Screen, terminal/lib, terminal/page, terminal/point |
| terminal/SelectionGesture.zig | 636 | 37 | 37 | 已移植 | internal/gesture/gesture.go | 没有 deinit，丢弃前用 Reset 释放跟踪的 pin | terminal/PageList, terminal/Screen, terminal/ScreenSet, terminal/Selection, terminal/Terminal, terminal/lib, terminal/point |
| terminal/StringMap.zig | 77 | 3 | 0 | 不移植 |  | libghostty-vt 关闭 oniguruma，字符串与位置映射由 Screen.SelectionString 和 formatter.PinMap 提供 | terminal/Screen, terminal/Selection, terminal/formatter, terminal/point |
| terminal/Tabstops.zig | 115 | 7 | 6 | 已移植 | internal/tabstops/tabstops.go |  |  |
| terminal/Terminal.zig | 3428 | 517 | 509 | 已移植 | internal/terminal/{terminal,print,cursor,edit,reset}.go | 没有分配失败；标题和工作目录是字符串 | simd/main, terminal/PageList, terminal/Screen, terminal/ScreenSet, terminal/Tabstops, terminal/ansi, terminal/apc/glyph, terminal/charsets, terminal/color, terminal/csi, terminal/hyperlink, terminal/kitty, terminal/lib, terminal/modes, terminal/mouse, terminal/osc, terminal/page, terminal/point, terminal/sgr, terminal/size, terminal/stream_terminal, terminal/style, terminal/xt_checksum, unicode/main |
| terminal/UTF8Decoder.zig | 46 | 3 | 3 | 已移植 | internal/parser/utf8.go |  |  |
| terminal/ansi.zig | 68 | 0 | 0 | 已移植 | internal/ansi/ansi.go |  | terminal/lib |
| terminal/apc/glyph/Glossary.zig | 198 | 11 | 11 | 已移植 | internal/apc/glyph/glossary.go | 约束只有用到的几项 | font/Glyph, font/opentype/glyf, terminal/apc/glyph/request |
| terminal/apc/glyph/execute.zig | 108 | 12 | 12 | 已移植 | internal/apc/glyph/execute.go |  | terminal/apc/glyph/Glossary, terminal/apc/glyph/request, terminal/apc/glyph/response |
| terminal/apc/glyph/request.zig | 391 | 19 | 19 | 已移植 | internal/apc/glyph/request.go |  | font/opentype/glyf, terminal/fraction |
| terminal/apc/glyph/response.zig | 123 | 12 | 12 | 已移植 | internal/apc/glyph/response.go |  |  |
| terminal/apc/glyph.zig | 9 | 1 | 0 | 已移植 | internal/apc/glyph/ | 只是 import 汇总和协议说明 | terminal/apc/glyph/Glossary, terminal/apc/glyph/execute, terminal/apc/glyph/request, terminal/apc/glyph/response |
| terminal/apc.zig | 305 | 22 | 22 | 已移植 | internal/apc/apc.go |  | terminal/apc/glyph, terminal/kitty/graphics |
| terminal/bitmap_allocator.zig | 197 | 26 | 26 | 已移植 | internal/page/bitmap.go |  | terminal/size |
| terminal/build_options.zig | 106 | 2 | 0 | 不移植 |  | Zig 构建选项 |  |
| terminal/c/abi/check.zig | 593 | 10 | 0 | 不移植 |  | C 接口层 |  |
| terminal/c/abi_test.zig | 299 | 2 | 0 | 不移植 |  | C 接口层 | terminal/c/types |
| terminal/c/allocator.zig | 22 | 6 | 0 | 不移植 |  | C 接口层 | terminal/lib |
| terminal/c/build_info.zig | 123 | 13 | 0 | 不移植 |  | C 接口层 | terminal/c/result, terminal/lib |
| terminal/c/cell.zig | 121 | 8 | 0 | 不移植 |  | C 接口层 | terminal/c/result, terminal/c/style, terminal/color, terminal/lib, terminal/page |
| terminal/c/color.zig | 177 | 23 | 0 | 不移植 |  | C 接口层 | terminal/c/result, terminal/color, terminal/lib, terminal/x11_color |
| terminal/c/color_scheme.zig | 25 | 5 | 0 | 不移植 |  | C 接口层 | terminal/c/result, terminal/device_status, terminal/lib |
| terminal/c/focus.zig | 25 | 4 | 0 | 不移植 |  | C 接口层 | terminal/c/result, terminal/focus, terminal/lib |
| terminal/c/formatter.zig | 293 | 17 | 0 | 不移植 |  | C 接口层 | terminal/Terminal, terminal/c/grid_ref, terminal/c/io, terminal/c/result, terminal/c/selection, terminal/c/terminal, terminal/formatter, terminal/lib |
| terminal/c/grid_ref.zig | 145 | 11 | 0 | 不移植 |  | C 接口层 | terminal/PageList, terminal/c/cell, terminal/c/result, terminal/c/row, terminal/c/style, terminal/c/terminal, terminal/lib, terminal/page, terminal/point, terminal/size, terminal/style |
| terminal/c/grid_ref_tracked.zig | 83 | 4 | 0 | 不移植 |  | C 接口层 | terminal/PageList, terminal/c/grid_ref, terminal/c/result, terminal/c/terminal, terminal/lib, terminal/point |
| terminal/c/io.zig | 249 | 11 | 0 | 不移植 |  | C 接口层 | terminal/lib |
| terminal/c/key_encode.zig | 158 | 8 | 0 | 不移植 |  | C 接口层 | input/key_encode, terminal/Terminal, terminal/c/key_event, terminal/c/result, terminal/c/terminal, terminal/kitty/key, terminal/lib |
| terminal/c/key_event.zig | 137 | 6 | 0 | 不移植 |  | C 接口层 | input/key, terminal/c/result, terminal/lib |
| terminal/c/kitty_graphics.zig | 582 | 45 | 0 | 不移植 |  | C 接口层 | terminal/PageList, terminal/Terminal, terminal/c/grid_ref, terminal/c/result, terminal/c/selection, terminal/c/terminal, terminal/kitty/graphics_command, terminal/kitty/graphics_image, terminal/kitty/graphics_storage, terminal/lib, terminal/render |
| terminal/c/main.zig | 246 | 7 | 0 | 不移植 |  | C 接口层 | terminal/c/allocator, terminal/c/build_info, terminal/c/cell, terminal/c/color, terminal/c/color_scheme, terminal/c/focus, terminal/c/formatter, terminal/c/grid_ref, terminal/c/grid_ref_tracked, terminal/c/io, terminal/c/key_encode, terminal/c/key_event, terminal/c/kitty_graphics, terminal/c/modes, terminal/c/mouse_encode, terminal/c/mouse_event, terminal/c/osc, terminal/c/paste, terminal/c/render, terminal/c/result, terminal/c/row, terminal/c/search, terminal/c/selection, terminal/c/selection_gesture, terminal/c/sgr, terminal/c/size_report, terminal/c/snapshot, terminal/c/style, terminal/c/sys, terminal/c/terminal, terminal/c/types, terminal/c/unicode, terminal/lib |
| terminal/c/modes.zig | 38 | 7 | 0 | 不移植 |  | C 接口层 | terminal/c/result, terminal/lib, terminal/modes |
| terminal/c/mouse_encode.zig | 262 | 10 | 0 | 不移植 |  | C 接口层 | input/mouse_encode, terminal/Terminal, terminal/c/mouse_event, terminal/c/result, terminal/c/terminal, terminal/lib, terminal/mouse, terminal/point |
| terminal/c/mouse_event.zig | 101 | 5 | 0 | 不移植 |  | C 接口层 | input/key, input/mouse, input/mouse_encode, terminal/c/result, terminal/lib |
| terminal/c/osc.zig | 132 | 6 | 0 | 不移植 |  | C 接口层 | terminal/c/result, terminal/lib, terminal/osc |
| terminal/c/paste.zig | 210 | 17 | 0 | 不移植 |  | C 接口层 | input/paste, terminal/c/io, terminal/c/result, terminal/c/terminal, terminal/clipboard, terminal/lib, terminal/paste |
| terminal/c/render.zig | 1134 | 63 | 0 | 不移植 |  | C 接口层 | terminal/PageList, terminal/Terminal, terminal/c/cell, terminal/c/result, terminal/c/row, terminal/c/style, terminal/c/terminal, terminal/c/types, terminal/color, terminal/cursor, terminal/lib, terminal/page, terminal/render, terminal/size, terminal/style |
| terminal/c/result.zig | 11 | 0 | 0 | 不移植 |  | C 接口层 |  |
| terminal/c/row.zig | 89 | 6 | 0 | 不移植 |  | C 接口层 | terminal/c/result, terminal/lib, terminal/page |
| terminal/c/search.zig | 376 | 18 | 0 | 不移植 |  | C 接口层 | terminal/c/result, terminal/c/selection, terminal/c/terminal, terminal/highlight, terminal/lib, terminal/search |
| terminal/c/selection.zig | 252 | 0 | 0 | 不移植 |  | C 接口层 | terminal/Selection, terminal/c/grid_ref, terminal/c/result, terminal/c/terminal, terminal/lib, terminal/point, terminal/selection_codepoints |
| terminal/c/selection_gesture.zig | 676 | 19 | 0 | 不移植 |  | C 接口层 | terminal/SelectionGesture, terminal/c/grid_ref, terminal/c/result, terminal/c/selection, terminal/c/terminal, terminal/c/types, terminal/lib, terminal/point, terminal/selection_codepoints |
| terminal/c/sgr.zig | 109 | 3 | 0 | 不移植 |  | C 接口层 | terminal/c/result, terminal/lib, terminal/sgr |
| terminal/c/size_report.zig | 28 | 5 | 0 | 不移植 |  | C 接口层 | terminal/c/result, terminal/lib, terminal/size_report |
| terminal/c/snapshot.zig | 713 | 8 | 0 | 不移植 |  | C 接口层 | terminal/Screen, terminal/apc, terminal/c/io, terminal/c/kitty_graphics, terminal/c/result, terminal/c/terminal, terminal/kitty/graphics_storage, terminal/lib, terminal/snapshot/main |
| terminal/c/style.zig | 135 | 3 | 0 | 不移植 |  | C 接口层 | terminal/color, terminal/lib, terminal/sgr, terminal/style |
| terminal/c/sys.zig | 219 | 10 | 0 | 不移植 |  | C 接口层 | terminal/c/result, terminal/lib, terminal/sys |
| terminal/c/terminal.zig | 1739 | 148 | 0 | 不移植 |  | C 接口层 | terminal/PageList, terminal/Screen, terminal/ScreenSet, terminal/Terminal, terminal/apc, terminal/c/cell, terminal/c/grid_ref, terminal/c/grid_ref_tracked, terminal/c/io, terminal/c/kitty_graphics, terminal/c/result, terminal/c/row, terminal/c/search, terminal/c/selection, terminal/c/style, terminal/c/types, terminal/clipboard, terminal/color, terminal/device_attributes, terminal/device_status, terminal/kitty/clipboard, terminal/kitty/key, terminal/lib, terminal/mem, terminal/modes, terminal/mouse, terminal/osc, terminal/point, terminal/size, terminal/size_report, terminal/snapshot/main, terminal/stream, terminal/stream_terminal |
| terminal/c/types.zig | 1310 | 11 | 0 | 不移植 |  | C 接口层 | input/key, input/mouse, terminal/Selection, terminal/c/build_info, terminal/c/cell, terminal/c/color, terminal/c/formatter, terminal/c/grid_ref, terminal/c/io, terminal/c/key_encode, terminal/c/kitty_graphics, terminal/c/mouse_encode, terminal/c/mouse_event, terminal/c/osc, terminal/c/paste, terminal/c/render, terminal/c/result, terminal/c/row, terminal/c/search, terminal/c/selection, terminal/c/selection_gesture, terminal/c/size_report, terminal/c/snapshot, terminal/c/style, terminal/c/sys, terminal/c/terminal, terminal/clipboard, terminal/color, terminal/cursor, terminal/device_status, terminal/focus, terminal/formatter, terminal/lib, terminal/modes, terminal/mouse, terminal/page, terminal/point, terminal/sgr |
| terminal/c/unicode.zig | 24 | 8 | 0 | 不移植 |  | C 接口层 | terminal/lib, unicode/main |
| terminal/c/version_test.zig | 22 | 3 | 0 | 不移植 |  | C 接口层 |  |
| terminal/charsets.zig | 73 | 1 | 1 | 已移植 | internal/charset/charset.go |  |  |
| terminal/clipboard.zig | 105 | 1 | 1 | 已移植 | internal/clipboard/clipboard.go | MimeReader 换成函数 |  |
| terminal/color.zig | 541 | 29 | 26 | 已移植 | internal/color/color.go |  | terminal/fraction, terminal/lib, terminal/x11_color |
| terminal/compress/Page.zig | 61 | 4 | 4 | 已移植 | internal/page/compress.go | 压缩的是序列化的切片 | terminal/compress/lz4, terminal/page |
| terminal/compress/lz4.zig | 393 | 13 | 12 | 已移植 | internal/lz4/lz4.go |  |  |
| terminal/compress/lz4_differential.zig | 336 | 2 | 2 | 已移植 | internal/lz4/differential_test.go | 只有测试 | terminal/compress/lz4 |
| terminal/compress.zig | 2 | 1 | 0 | 已移植 | internal/lz4/lz4.go, internal/page/compress.go | 只是 import 汇总 | terminal/compress/Page, terminal/compress/lz4 |
| terminal/csi.zig | 35 | 0 | 0 | 已移植 | internal/ansi/csi.go |  | terminal/lib |
| terminal/cursor.zig | 7 | 0 | 0 | 已移植 | internal/screen/cursor.go |  |  |
| terminal/dcs.zig | 271 | 12 | 11 | 已移植 | internal/dcs/dcs.go | 不含 tmux 控制模式；DECRQSS 的值由调用方传入 | terminal/main |
| terminal/device_attributes.zig | 111 | 7 | 7 | 已移植 | internal/report/attributes.go |  | terminal/lib |
| terminal/device_status.zig | 131 | 6 | 5 | 已移植 | internal/report/status.go |  | terminal/device_attributes, terminal/lib |
| terminal/dnd.zig | 130 | 1 | 1 | 已移植 | internal/dnd/dnd.go | 类型列表是切片 |  |
| terminal/focus.zig | 16 | 2 | 2 | 已移植 | internal/report/focus.go |  | terminal/lib |
| terminal/formatter.zig | 1523 | 127 | 127 | 已移植 | internal/formatter/{page,list}.go, internal/screen/formatter.go, internal/terminal/formatter.go | 没有单独的快速路径 | terminal/PageList, terminal/Screen, terminal/Selection, terminal/Terminal, terminal/charsets, terminal/color, terminal/hyperlink, terminal/kitty, terminal/lib, terminal/modes, terminal/page, terminal/point, terminal/size, terminal/style |
| terminal/fraction.zig | 46 | 1 | 1 | 已移植 | internal/color/fraction.go |  |  |
| terminal/hash_map.zig | 701 | 27 | 25 | 已移植 | internal/page/hashmap.go | 键是格子下标，只有页用到的操作 | terminal/size |
| terminal/highlight.zig | 138 | 0 | 0 | 已移植 | internal/pagelist/highlight.go | 三种范围都由 pin 组成，放在 pagelist | terminal/PageList, terminal/Screen, terminal/size |
| terminal/hyperlink.zig | 172 | 0 | 0 | 已移植 | internal/page/hyperlink.go |  | terminal/hash_map, terminal/page, terminal/ref_counted_set, terminal/size |
| terminal/kitty/clipboard.zig | 32 | 1 | 0 | 已移植 | internal/kitty/clipboard/ | 只是 import 汇总和协议说明 | terminal/kitty/clipboard_command, terminal/kitty/clipboard_grants, terminal/kitty/clipboard_response, terminal/kitty/clipboard_write, terminal/osc, terminal/osc/parsers/kitty_clipboard_protocol |
| terminal/kitty/clipboard_command.zig | 164 | 19 | 19 | 已移植 | internal/kitty/clipboard/command.go |  | simd/main, terminal/clipboard, terminal/osc/parsers/kitty_clipboard_protocol |
| terminal/kitty/clipboard_grants.zig | 94 | 8 | 6 | 已移植 | internal/kitty/clipboard/grants.go |  | terminal/kitty/clipboard_command, terminal/sys |
| terminal/kitty/clipboard_response.zig | 142 | 15 | 15 | 已移植 | internal/kitty/clipboard/response.go |  | terminal/clipboard, terminal/osc, terminal/osc/parsers/kitty_clipboard_protocol |
| terminal/kitty/clipboard_write.zig | 218 | 21 | 21 | 已移植 | internal/kitty/clipboard/write.go |  | simd/main, terminal/clipboard, terminal/kitty/clipboard_command |
| terminal/kitty/color.zig | 61 | 2 | 2 | 已移植 | internal/osc/kitty_color.go |  | terminal/lib, terminal/main |
| terminal/kitty/dnd.zig | 42 | 1 | 0 | 已移植 | internal/kitty/dnd/ | 只是 import 汇总和协议说明 | terminal/kitty/dnd_command, terminal/kitty/dnd_drag, terminal/kitty/dnd_drop, terminal/kitty/dnd_embed, terminal/kitty/dnd_response, terminal/kitty/dnd_state |
| terminal/kitty/dnd_command.zig | 151 | 11 | 11 | 已移植 | internal/kitty/dnd/command.go |  |  |
| terminal/kitty/dnd_drag.zig | 681 | 0 | 0 | 已移植 | internal/kitty/dnd/drag.go |  | simd/main, terminal/kitty/dnd_command, terminal/kitty/dnd_drop, terminal/kitty/dnd_response, terminal/osc |
| terminal/kitty/dnd_drop.zig | 450 | 0 | 0 | 已移植 | internal/kitty/dnd/drop.go |  | terminal/dnd, terminal/kitty/dnd_command, terminal/kitty/dnd_response, terminal/osc |
| terminal/kitty/dnd_embed.zig | 222 | 0 | 0 | 已移植 | internal/kitty/dnd/state.go |  | terminal/dnd, terminal/kitty/dnd_command, terminal/kitty/dnd_drop, terminal/kitty/dnd_state |
| terminal/kitty/dnd_response.zig | 102 | 6 | 6 | 已移植 | internal/kitty/dnd/response.go |  | terminal/osc |
| terminal/kitty/dnd_state.zig | 250 | 0 | 0 | 已移植 | internal/kitty/dnd/state.go |  | terminal/kitty/dnd_command, terminal/kitty/dnd_drag, terminal/kitty/dnd_drop, terminal/kitty/dnd_response, terminal/osc |
| terminal/kitty/dnd_test.zig | 71 | 63 | 63 | 已移植 | internal/kitty/dnd/{drop,drag}_test.go | 只有测试 | terminal/kitty/dnd, terminal/osc |
| terminal/kitty/graphics.zig | 18 | 1 | 0 | 已移植 | internal/kitty/graphics/ | 只是 import 汇总 | terminal/kitty/graphics_animation, terminal/kitty/graphics_command, terminal/kitty/graphics_exec, terminal/kitty/graphics_image, terminal/kitty/graphics_pixel, terminal/kitty/graphics_render, terminal/kitty/graphics_storage, terminal/kitty/graphics_unicode |
| terminal/kitty/graphics_animation.zig | 62 | 1 | 1 | 已移植 | internal/kitty/graphics/animation.go |  |  |
| terminal/kitty/graphics_command.zig | 839 | 38 | 38 | 已移植 | internal/kitty/graphics/command.go |  | simd/main, terminal/lib |
| terminal/kitty/graphics_exec.zig | 849 | 73 | 73 | 已移植 | internal/kitty/graphics/exec.go | 终端改为接口 | terminal/Terminal, terminal/kitty/graphics_animation, terminal/kitty/graphics_command, terminal/kitty/graphics_image, terminal/kitty/graphics_pixel, terminal/kitty/graphics_storage |
| terminal/kitty/graphics_image.zig | 602 | 41 | 40 | 已移植 | internal/kitty/graphics/{image,load,system_*}.go | 不含只给调试用的 debugDump、withoutData；PNG 由调用方解码 | terminal/PageList, terminal/kitty/graphics_animation, terminal/kitty/graphics_command, terminal/kitty/windows, terminal/sys |
| terminal/kitty/graphics_pixel.zig | 90 | 6 | 6 | 已移植 | internal/kitty/graphics/pixel.go | 混合公式取自 Wuffs | terminal/kitty/graphics_command |
| terminal/kitty/graphics_render.zig | 14 | 0 | 0 | 已移植 | internal/kitty/graphics/unicode.go |  | terminal/main |
| terminal/kitty/graphics_storage.zig | 1406 | 76 | 76 | 已移植 | internal/kitty/graphics/{storage,delete,placement}.go | 测试在真正的终端上跑 | terminal/PageList, terminal/Screen, terminal/kitty/graphics_animation, terminal/kitty/graphics_command, terminal/kitty/graphics_image, terminal/kitty/graphics_pixel, terminal/main, terminal/point, terminal/size |
| terminal/kitty/graphics_unicode.zig | 610 | 6 | 6 | 已移植 | internal/kitty/graphics/{unicode,diacritics}.go |  | terminal/main |
| terminal/kitty/key.zig | 64 | 5 | 5 | 已移植 | internal/kitty/key.go |  |  |
| terminal/kitty/windows.zig | 58 | 6 | 6 | 已移植 | internal/kitty/graphics/windows.go |  |  |
| terminal/kitty.zig | 9 | 1 | 0 | 已移植 | internal/kitty/ | 只是 import 汇总 | terminal/kitty/clipboard, terminal/kitty/color, terminal/kitty/dnd, terminal/kitty/graphics, terminal/kitty/key |
| terminal/lib.zig | 63 | 1 | 0 | 不移植 |  | C 与 Zig 双目标的类型工具 | terminal/build_options |
| terminal/main.zig | 89 | 1 | 0 | 不移植 |  | Zig 包入口 | terminal/PageList, terminal/Parser, terminal/Screen, terminal/ScreenSet, terminal/Selection, terminal/SelectionGesture, terminal/StringMap, terminal/Terminal, terminal/ansi, terminal/apc, terminal/build_options, terminal/c/main, terminal/charsets, terminal/clipboard, terminal/color, terminal/csi, terminal/dcs, terminal/device_attributes, terminal/device_status, terminal/dnd, terminal/focus, terminal/formatter, terminal/highlight, terminal/kitty, terminal/mem, terminal/modes, terminal/mouse, terminal/osc, terminal/page, terminal/parse_table, terminal/paste, terminal/point, terminal/render, terminal/search, terminal/sgr, terminal/size, terminal/size_report, terminal/snapshot/main, terminal/stream, terminal/stream_terminal, terminal/style, terminal/sys, terminal/tmux, terminal/x11_color, terminal/xt_checksum |
| terminal/mem.zig | 133 | 4 | 0 | 不移植 |  | Zig 内存工具，Go 由运行时负责 |  |
| terminal/modes.zig | 258 | 20 | 17 | 已移植 | internal/mode/mode.go |  |  |
| terminal/mouse.zig | 131 | 3 | 1 | 已移植 | internal/mouse/mouse.go |  | terminal/lib |
| terminal/osc/encoding.zig | 16 | 1 | 1 | 已移植 | internal/osc/encoding.go |  |  |
| terminal/osc/kitty_metadata.zig | 47 | 2 | 2 | 已移植 | internal/osc/kitty_metadata.go |  |  |
| terminal/osc/parsers/change_window_icon.zig | 18 | 1 | 1 | 已移植 | internal/osc/simple.go |  | terminal/osc |
| terminal/osc/parsers/change_window_title.zig | 18 | 7 | 7 | 已移植 | internal/osc/simple.go |  | terminal/osc |
| terminal/osc/parsers/clipboard_operation.zig | 46 | 5 | 5 | 已移植 | internal/osc/simple.go |  | terminal/osc |
| terminal/osc/parsers/color.zig | 264 | 13 | 12 | 已移植 | internal/osc/color.go |  | terminal/color, terminal/lib, terminal/osc |
| terminal/osc/parsers/hierarchical_context.zig | 238 | 20 | 20 | 已移植 | internal/osc/hierarchical_context.go |  | terminal/lib, terminal/osc |
| terminal/osc/parsers/hyperlink.zig | 49 | 8 | 8 | 已移植 | internal/osc/simple.go |  | terminal/osc |
| terminal/osc/parsers/iterm2.zig | 167 | 19 | 19 | 已移植 | internal/osc/iterm2.go |  | simd/main, terminal/osc |
| terminal/osc/parsers/kitty_clipboard_protocol.zig | 118 | 27 | 27 | 已移植 | internal/osc/kitty_clipboard.go |  | terminal/osc, terminal/osc/encoding, terminal/osc/kitty_metadata |
| terminal/osc/parsers/kitty_color.zig | 72 | 5 | 4 | 已移植 | internal/osc/kitty_color.go |  | terminal/color, terminal/kitty/color, terminal/osc |
| terminal/osc/parsers/kitty_desktop_notification.zig | 244 | 58 | 58 | 已移植 | internal/osc/kitty_notification.go |  | terminal/lib, terminal/osc, terminal/osc/encoding, terminal/osc/kitty_metadata |
| terminal/osc/parsers/kitty_dnd_protocol.zig | 34 | 5 | 5 | 已移植 | internal/osc/kitty_dnd.go |  | terminal/osc |
| terminal/osc/parsers/kitty_text_sizing.zig | 115 | 9 | 9 | 已移植 | internal/osc/kitty_text_sizing.go |  | terminal/lib, terminal/osc, terminal/osc/encoding |
| terminal/osc/parsers/mouse_shape.zig | 22 | 1 | 1 | 已移植 | internal/osc/simple.go |  | terminal/osc |
| terminal/osc/parsers/osc9.zig | 264 | 62 | 62 | 已移植 | internal/osc/osc9.go |  | terminal/lib, terminal/osc |
| terminal/osc/parsers/program_status.zig | 212 | 17 | 17 | 已移植 | internal/osc/program_status.go |  | terminal/lib, terminal/osc, terminal/osc/encoding, terminal/osc/kitty_metadata |
| terminal/osc/parsers/report_pwd.zig | 20 | 2 | 2 | 已移植 | internal/osc/simple.go |  | terminal/osc |
| terminal/osc/parsers/rxvt_extension.zig | 40 | 1 | 1 | 已移植 | internal/osc/simple.go |  | terminal/osc |
| terminal/osc/parsers/semantic_prompt.zig | 263 | 65 | 65 | 已移植 | internal/osc/semantic_prompt.go |  | os/string_encoding, terminal/lib, terminal/osc |
| terminal/osc/parsers/unknown.zig | 16 | 13 | 9 | 已移植 | internal/osc/simple.go |  | terminal/osc |
| terminal/osc/parsers.zig | 20 | 1 | 0 | 已移植 | internal/osc/states.go | 只是 import 汇总 | terminal/osc/parsers/change_window_icon, terminal/osc/parsers/change_window_title, terminal/osc/parsers/clipboard_operation, terminal/osc/parsers/color, terminal/osc/parsers/hierarchical_context, terminal/osc/parsers/hyperlink, terminal/osc/parsers/iterm2, terminal/osc/parsers/kitty_clipboard_protocol, terminal/osc/parsers/kitty_color, terminal/osc/parsers/kitty_desktop_notification, terminal/osc/parsers/kitty_dnd_protocol, terminal/osc/parsers/kitty_text_sizing, terminal/osc/parsers/mouse_shape, terminal/osc/parsers/osc9, terminal/osc/parsers/program_status, terminal/osc/parsers/report_pwd, terminal/osc/parsers/rxvt_extension, terminal/osc/parsers/semantic_prompt, terminal/osc/parsers/unknown |
| terminal/osc.zig | 767 | 8 | 6 | 已移植 | internal/osc/{command,parser,states}.go |  | terminal/kitty/color, terminal/lib, terminal/osc/encoding, terminal/osc/parsers |
| terminal/page.zig | 1751 | 69 | 69 | 已移植 | internal/page/{page,layout,cell,row}.go |  | terminal/bitmap_allocator, terminal/color, terminal/hash_map, terminal/hyperlink, terminal/kitty, terminal/size, terminal/style |
| terminal/parse_table.zig | 214 | 4 | 4 | 已移植 | internal/parser/table.go | 启动时生成 | terminal/Parser |
| terminal/paste.zig | 101 | 1 | 0 | 已移植 | internal/terminal/clipboard.go |  | input/paste, terminal/Terminal, terminal/clipboard, terminal/kitty/clipboard |
| terminal/point.zig | 58 | 0 | 0 | 已移植 | internal/point/point.go |  | terminal/lib, terminal/size |
| terminal/ref_counted_set.zig | 437 | 7 | 7 | 已移植 | internal/page/refset.go |  | terminal/size |
| terminal/render.zig | 1668 | 63 | 62 | 已移植 | internal/render/{render,row,kitty}.go | 无 ArenaAllocator，按行切片复用 | terminal/PageList, terminal/Screen, terminal/ScreenSet, terminal/Selection, terminal/Terminal, terminal/color, terminal/cursor, terminal/highlight, terminal/kitty, terminal/lib, terminal/page, terminal/point, terminal/size, terminal/style |
| terminal/search/Thread.zig | 374 | 1 | 0 | 不移植 |  | libghostty-vt 不包含（为 void），依赖应用的 xev 事件循环和定时器 | terminal/ScreenSet, terminal/Terminal, terminal/highlight, terminal/point, terminal/search/screen, terminal/search/terminal |
| terminal/search/active.zig | 50 | 2 | 2 | 已移植 | internal/search/active.go |  | terminal/PageList, terminal/Terminal, terminal/highlight, terminal/point, terminal/search/sliding_window, terminal/size |
| terminal/search/pagelist.zig | 64 | 10 | 10 | 已移植 | internal/search/pagelist.go |  | terminal/Terminal, terminal/highlight, terminal/main, terminal/search/sliding_window |
| terminal/search/screen.zig | 565 | 24 | 22 | 已移植 | internal/search/screen.go |  | terminal/PageList, terminal/Screen, terminal/Terminal, terminal/highlight, terminal/point, terminal/search/active, terminal/search/pagelist, terminal/search/sliding_window, terminal/size |
| terminal/search/sliding_window.zig | 418 | 26 | 26 | 已移植 | internal/search/{circbuf,window}.go |  | terminal/formatter, terminal/main |
| terminal/search/terminal.zig | 263 | 7 | 7 | 已移植 | internal/search/terminal.go |  | terminal/ScreenSet, terminal/Terminal, terminal/highlight, terminal/point, terminal/search/screen, terminal/search/viewport |
| terminal/search/viewport.zig | 130 | 6 | 6 | 已移植 | internal/search/viewport.go |  | terminal/PageList, terminal/Terminal, terminal/highlight, terminal/point, terminal/search/sliding_window, terminal/size |
| terminal/search.zig | 10 | 1 | 0 | 已移植 | internal/search/ | 只是 import 汇总；没有 Thread | terminal/search/Thread, terminal/search/active, terminal/search/pagelist, terminal/search/screen, terminal/search/terminal, terminal/search/viewport |
| terminal/selection_codepoints.zig | 23 | 0 | 0 | 已移植 | internal/screen/codepoints.go |  |  |
| terminal/sgr.zig | 355 | 31 | 30 | 已移植 | internal/sgr/sgr.go |  | terminal/Parser, terminal/color, terminal/lib |
| terminal/size.zig | 89 | 5 | 0 | 已移植 | internal/page/layout.go | 偏移改为切片下标，只留容量的整数类型 |  |
| terminal/size_report.zig | 75 | 6 | 6 | 已移植 | internal/report/size.go |  | terminal/lib, terminal/size |
| terminal/snapshot/checkpoint.zig | 38 | 4 | 4 | 已移植 | internal/snapshot/checkpoint.go |  | terminal/snapshot/fixture, terminal/snapshot/record |
| terminal/snapshot/continuation.zig | 76 | 6 | 6 | 已移植 | internal/snapshot/continuation.go |  | terminal/snapshot/fixture, terminal/snapshot/record, terminal/stream_continuation |
| terminal/snapshot/envelope.zig | 33 | 3 | 3 | 已移植 | internal/snapshot/envelope.go |  | terminal/snapshot/fixture, terminal/snapshot/io |
| terminal/snapshot/fixture.zig | 320 | 0 | 0 | 已移植 | internal/snapshot/fixture_test.go | 黄金向量测试工具 | terminal/snapshot/envelope, terminal/snapshot/record |
| terminal/snapshot/grid.zig | 946 | 15 | 15 | 已移植 | internal/snapshot/grid.go |  | terminal/hyperlink, terminal/page, terminal/snapshot/fixture, terminal/snapshot/io, terminal/style |
| terminal/snapshot/history.zig | 208 | 5 | 5 | 已移植 | internal/snapshot/history.go |  | terminal/PageList, terminal/Screen, terminal/ScreenSet, terminal/page, terminal/snapshot/fixture, terminal/snapshot/io, terminal/snapshot/kitty, terminal/snapshot/page, terminal/snapshot/record, terminal/snapshot/screen |
| terminal/snapshot/hyperlink.zig | 207 | 8 | 7 | 已移植 | internal/snapshot/hyperlink.go |  | terminal/hyperlink, terminal/page, terminal/size, terminal/snapshot/fixture, terminal/snapshot/io |
| terminal/snapshot/io.zig | 17 | 1 | 1 | 已移植 | internal/snapshot/io.go |  |  |
| terminal/snapshot/kitty.zig | 1571 | 23 | 23 | 已移植 | internal/snapshot/kitty.go |  | terminal/PageList, terminal/Screen, terminal/ScreenSet, terminal/Terminal, terminal/kitty, terminal/kitty/graphics_command, terminal/render, terminal/snapshot/envelope, terminal/snapshot/fixture, terminal/snapshot/io, terminal/snapshot/record, terminal/snapshot/snapshot |
| terminal/snapshot/main.zig | 24 | 1 | 0 | 已移植 | internal/snapshot/ | 只是 import 汇总 | terminal/snapshot/checkpoint, terminal/snapshot/continuation, terminal/snapshot/envelope, terminal/snapshot/grid, terminal/snapshot/history, terminal/snapshot/hyperlink, terminal/snapshot/kitty, terminal/snapshot/page, terminal/snapshot/record, terminal/snapshot/screen, terminal/snapshot/snapshot, terminal/snapshot/style, terminal/snapshot/terminal |
| terminal/snapshot/page.zig | 380 | 24 | 24 | 已移植 | internal/snapshot/page.go |  | terminal/hyperlink, terminal/page, terminal/size, terminal/snapshot/fixture, terminal/snapshot/grid, terminal/snapshot/hyperlink, terminal/snapshot/io, terminal/snapshot/record, terminal/snapshot/style, terminal/style |
| terminal/snapshot/record.zig | 278 | 11 | 11 | 已移植 | internal/snapshot/record.go |  | terminal/snapshot/fixture, terminal/snapshot/io |
| terminal/snapshot/screen.zig | 833 | 23 | 23 | 已移植 | internal/snapshot/screen.go |  | terminal/PageList, terminal/Screen, terminal/ScreenSet, terminal/ansi, terminal/charsets, terminal/hyperlink, terminal/kitty, terminal/osc, terminal/page, terminal/size, terminal/snapshot/fixture, terminal/snapshot/grid, terminal/snapshot/hyperlink, terminal/snapshot/io, terminal/snapshot/page, terminal/snapshot/record, terminal/snapshot/style, terminal/style |
| terminal/snapshot/snapshot.zig | 598 | 22 | 21 | 已移植 | internal/snapshot/snapshot.go |  | terminal/PageList, terminal/Screen, terminal/ScreenSet, terminal/Terminal, terminal/kitty, terminal/size, terminal/snapshot/checkpoint, terminal/snapshot/continuation, terminal/snapshot/envelope, terminal/snapshot/fixture, terminal/snapshot/history, terminal/snapshot/kitty, terminal/snapshot/page, terminal/snapshot/record, terminal/snapshot/screen, terminal/snapshot/terminal, terminal/stream_terminal |
| terminal/snapshot/style.zig | 153 | 7 | 7 | 已移植 | internal/snapshot/style.go |  | terminal/sgr, terminal/snapshot/fixture, terminal/style |
| terminal/snapshot/terminal.zig | 771 | 12 | 12 | 已移植 | internal/snapshot/terminal.go |  | terminal/Screen, terminal/ScreenSet, terminal/Tabstops, terminal/Terminal, terminal/ansi, terminal/color, terminal/modes, terminal/mouse, terminal/osc, terminal/snapshot/fixture, terminal/snapshot/io, terminal/snapshot/record |
| terminal/stream.zig | 3165 | 97 | 94 | 已移植 | internal/stream/{handler,stream,dispatch,boundary}.go, internal/parser/fast.go | 动作改为接口的方法，没有日志 | simd/main, terminal/Parser, terminal/UTF8Decoder, terminal/ansi, terminal/charsets, terminal/csi, terminal/device_attributes, terminal/device_status, terminal/kitty, terminal/lib, terminal/modes, terminal/mouse, terminal/osc, terminal/sgr, terminal/stream_continuation, terminal/xt_checksum |
| terminal/stream_continuation.zig | 250 | 11 | 10 | 已移植 | internal/stream/continuation.go |  | terminal/Parser, terminal/UTF8Decoder |
| terminal/stream_terminal.zig | 1831 | 156 | 150 | 已移植 | internal/terminal/{handler,color,clipboard}.go | 动作是接口的方法，effects 是函数字段；剪贴板的回答是返回值 | simd/main, terminal/Screen, terminal/Terminal, terminal/apc, terminal/clipboard, terminal/color, terminal/csi, terminal/dcs, terminal/device_attributes, terminal/device_status, terminal/dnd, terminal/kitty/clipboard, terminal/kitty/color, terminal/kitty/dnd, terminal/lib, terminal/modes, terminal/osc, terminal/osc/parsers/color, terminal/paste, terminal/size_report, terminal/stream, terminal/xt_checksum |
| terminal/style.zig | 505 | 41 | 41 | 已移植 | internal/page/style.go | 不含只给调试日志用的 format | terminal/color, terminal/page, terminal/ref_counted_set, terminal/sgr, terminal/size |
| terminal/sys.zig | 40 | 1 | 0 | 已移植 | internal/kitty/graphics/load.go | PNG 解码是存储的字段；随机数没有可替换的来源，用到时直接用 crypto/rand |  |
| terminal/tmux/control.zig | 460 | 33 | 0 | 不移植 |  | tmux 控制模式 |  |
| terminal/tmux/layout.zig | 170 | 44 | 0 | 不移植 |  | tmux 控制模式 |  |
| terminal/tmux/output.zig | 191 | 46 | 0 | 不移植 |  | tmux 控制模式 |  |
| terminal/tmux/viewer.zig | 1068 | 19 | 0 | 不移植 |  | tmux 控制模式 | terminal/Screen, terminal/ScreenSet, terminal/Terminal, terminal/cursor, terminal/size, terminal/stream_terminal, terminal/tmux/control, terminal/tmux/layout, terminal/tmux/output |
| terminal/tmux.zig | 7 | 1 | 0 | 不移植 |  | tmux 控制模式 | terminal/tmux/control, terminal/tmux/layout, terminal/tmux/output, terminal/tmux/viewer |
| terminal/x11_color.zig | 51 | 2 | 2 | 已移植 | internal/color/x11.go |  | terminal/color |
| terminal/xt_checksum.zig | 125 | 12 | 12 | 已移植 | internal/report/checksum.go, internal/screen/checksum.go |  | terminal/PageList, terminal/Screen, terminal/Selection, terminal/Terminal, terminal/page, terminal/point, terminal/style |
| unicode/grapheme.zig | 150 | 8 | 8 | 已移植 | internal/unicode/grapheme.go |  | unicode/props_table |
| unicode/lut.zig | 132 | 0 | 0 | 已移植 | internal/unicode/{props,gen/main}.go |  |  |
| unicode/main.zig | 13 | 2 | 1 | 已移植 | internal/unicode/props.go |  | unicode/grapheme, unicode/lut, unicode/props, unicode/props_table, unicode/utf8 |
| unicode/props.zig | 33 | 0 | 0 | 已移植 | internal/unicode/props.go |  |  |
| unicode/props_table.zig | 11 | 0 | 0 | 已移植 | internal/unicode/tables.go | 提交生成结果 | unicode/lut, unicode/props |
| unicode/props_uucode.zig | 46 | 1 | 1 | 已移植 | internal/unicode/{ucd/ucd,gen/main}.go |  | unicode/lut, unicode/props |
| unicode/symbols_table.zig | 10 | 0 | 0 | 不移植 |  | 只有绘制用到 | unicode/lut |
| unicode/symbols_uucode.zig | 30 | 1 | 0 | 不移植 |  | 只有绘制用到 | unicode/lut |
| unicode/utf8.zig | 17 | 1 | 1 | 已移植 | internal/unicode/utf8.go |  | simd/main |
| simd/base64.zig | 155 | 8 | 8 | 已移植 | internal/base64/base64.go | 没有 SIMD 版，行为照默认的 SIMD 构建 | simd/base64_scalar |
| simd/base64_scalar.zig | 124 | 0 | 0 | 不移植 |  | 只在没有 SIMD 的构建里用，行为不同，见 port.md |  |
| simd/codepoint_width.zig | 9 | 1 | 1 | 已移植 | internal/unicode/props.go | 查表，没有 SIMD 版 |  |
| simd/index_of.zig | 17 | 1 | 0 | 已移植 | internal/stream/decode.go | 用标准库 bytes.IndexByte |  |
| simd/main.zig | 11 | 1 | 0 | 不移植 |  | 只是 import 汇总和向量宽度 | simd/base64, simd/codepoint_width, simd/index_of, simd/utf8_count, simd/vt |
| simd/utf8_count.zig | 13 | 1 | 1 | 已移植 | internal/unicode/utf8.go | 用标准库，没有 SIMD 版 |  |
| simd/vt.zig | 116 | 21 | 21 | 已移植 | internal/stream/decode.go | 没有 SIMD 版 | simd/index_of |
| lib/parse_int.zig | 36 | 1 | 1 | 已移植 | internal/num/num.go |  |  |
| os/string_encoding.zig | 101 | 18 | 18 | 已移植 | internal/osc/encoding.go | urlPercentEncode 由 OSC 8 的输出端用到，随 formatter 移植 |  |
| input/key.zig | 650 | 4 | 4 | 已移植 | internal/input/{key,keys}.go | 没有 bindingHash 和 imgui 映射 | input/key_mods |
| input/key_encode.zig | 703 | 118 | 118 | 已移植 | internal/input/key_encode.go | 平台由选项决定 | input/function_keys, input/key, input/kitty, input/win32, terminal/Terminal, terminal/kitty/key |
| input/key_mods.zig | 322 | 24 | 2 | 已移植 | internal/input/mods.go | 没有 RemapSet |  |
| input/function_keys.zig | 232 | 1 | 0 | 已移植 | internal/input/function_keys.go |  | input/key |
| input/kitty.zig | 104 | 1 | 1 | 已移植 | internal/input/kitty.go |  | input/key |
| input/mouse.zig | 47 | 1 | 0 | 已移植 | internal/input/mouse.go | 只有 Action 和 Button；没有按钮是零值 |  |
| input/mouse_encode.zig | 181 | 24 | 24 | 已移植 | internal/input/{mouse_encode,size}.go | 越界的格子和像素夹紧 | input/key, input/mouse, terminal/main, terminal/point |
| input/paste.zig | 94 | 17 | 14 | 已移植 | internal/paste/paste.go | 没有原地修改的版本 | terminal/Terminal |
| input/win32.zig | 543 | 0 | 0 | 已移植 | internal/input/win32.go | 布局表用 Go 的数组；按键的重复次数照事件写 | input/key, input/keycodes |
| input/keycodes.zig | 442 | 2 | 0 | 不移植 |  | 各平台原生键码到按键的表，应用用；win32.go 只取了 Windows 的一列，internal/input/win32_test.go 覆盖它 | input/key |
| font/opentype/glyf.zig | 286 | 14 | 9 | 已移植 | internal/apc/glyph/glyf.go | 只有解码，不含查表和只给测试用的 size |  |
| font/Glyph.zig | 224 | 1 | 0 | 不移植 |  | 绘制；用到的设计尺寸和约束放在 glyph.Entry |  |
