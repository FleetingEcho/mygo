package editor

// PlainCaret leaves a caret with nothing selected to be only a caret, in
// every editor and diff: the word it is at is not lit where else it stands,
// and does not seed the find bar. Selections still do both. Set it before the
// first editor shows.
var PlainCaret bool
