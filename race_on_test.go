//go:build race

package onefont

// raceEnabled is true when the tests run under the race detector, which
// makes sync.Pool drop items at random.
const raceEnabled = true
