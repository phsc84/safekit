// Package guitest helps to test windows. A test binary has no manifest, so Thread switches common
// controls 6 and per-monitor DPI awareness v2 on, as the manifest of a program does. PointerArguments
// checks the source of a module for pointers that Windows could get too late. Only tests import it.
package guitest
