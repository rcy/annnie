package handlers

import "time"

// clock returns the current time. Tests replace it to get fixed output.
var clock = time.Now

// catchupDelay is the pause between the notes Catchup sends.
var catchupDelay = time.Second
