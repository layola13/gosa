#!/usr/bin/env python3
# 59342 experiment: sa_fs_read_file_view returns threadlocal scratch
# slice for <64K files (no dupe). Consume-before-next-read contract;
# gather/retain callers must NOT use view. Experiment only.
import pathlib
seg = pathlib.Path("/media/vdb/xiaohuoche/sagrep-gsa-58924")
std = seg / "sci/src/runtime/sa_std/std_fs.zig"
s = std.read_text()
anchor = "pub fn readWholeFileBuffer(path: []const u8, cap: usize) !sa_std.BufferHandle {"
assert anchor in s and "readWholeFileView" not in s
view_fn = '''
/// 59342 scratch-view: like readWholeFileBuffer, but a file that
/// ends inside the first 64K chunk is returned as a slice of the
/// threadlocal scratch -- no dupe alloc/copy/free. The slice is
/// invalidated by the next read on this thread; callers must
/// consume it before reading again. Large/scoped paths fall back
/// to readWholeFileBuffer exactly.
pub fn readWholeFileView(path: []const u8, cap: usize) !sa_std.BufferHandle {
    const ctx = try fsPathContext(path, false);
    const a = std.heap.smp_allocator;
    switch (ctx.policy.fs.mode) {
        .allow, .audit => {
            const file = try sio.cwd().openFile(path, .{ .mode = .read_only });
            defer file.close();
            if (cap == 0) {
                return .{ .allocator = a, .bytes = try file.readToEndAlloc(a, cap) };
            }
            const chunk = read_chunk_scratch[0..@min(cap, mmap_read_threshold)];
            const got = try readFull(file, chunk);
            if (got < chunk.len) {
                return .{ .allocator = a, .bytes = chunk[0..got] };
            }
            // Full chunk: large file, exact/mmap path (reopen via
            // buffer reader; chunk bytes discarded, priced rare).
            return readWholeFileBuffer(path, cap);
        },
        else => return .{ .allocator = a, .bytes = try @import("fs_read_scope.zig").readBoundBytes(a, ctx, path, cap) },
    }
}

'''
s = s.replace(anchor, view_fn + anchor, 1)
std.write_text(s)

fs = seg / "sci/src/runtime/sa_std/fs.zig"
t = fs.read_text()
old = "    const buffer = @import(\"std_fs.zig\").readWholeFileBuffer(path, cap) catch |err| return finishErr(err);\n    ptr_slot.* = @intFromPtr(buffer.bytes.ptr);"
assert old in t
t = t.replace(old, old.replace("readWholeFileBuffer", "readWholeFileView"), 1)
fs.write_text(t)
print("PATCH-OK")
