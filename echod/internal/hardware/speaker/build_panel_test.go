//go:build panel || doppler

package speaker

// panelBuild: the Panel's player scales what it queues by the step against Android's own level
// (gainForStep, paths_panel.go), and the Echo 1st gen's against its DSP's (volume_doppler.go), so a test that multiplies a queued peak by the step's gain counts the
// gain twice there.
const panelBuild = true
