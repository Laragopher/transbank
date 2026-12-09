package transbank

// Send exposes send to the tests, which run before the services exist.
var Send = send

// MaskTbkUser exposes maskTbkUser to the tests.
var MaskTbkUser = maskTbkUser

// EmulatorEntry exposes emulatorEntry to the tests.
type EmulatorEntry = emulatorEntry

// SaveEmulatorEntry exposes saveEntry to the tests.
var SaveEmulatorEntry = saveEntry
