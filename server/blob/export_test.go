package blob

// NextTempSeq is the sequence number the next Put of this process gives
// its temporary file (tests).
func NextTempSeq() uint64 { return tmpSeq.Load() + 1 }
