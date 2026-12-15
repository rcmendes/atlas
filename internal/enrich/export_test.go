package enrich

// AfterJournalRead is the test seam startJournal calls once it has read the Run journal and before it saves
// its own: a test runs a competing writer there to force the interleaving.
var AfterJournalRead = &afterJournalRead
