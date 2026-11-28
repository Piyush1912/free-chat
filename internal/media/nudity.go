package media

import "context"

// NudityDetector is the plug-in point for automatic nudity detection,
// which is on hold (docs/requirements.md, item 6). Nothing implements or
// calls it yet.
//
// The decided behaviour, for whoever builds it: a detected nude image is
// never refused. Upload calls IsNude after process and before save, the
// answer is stored with the image, and clients show it blurred with a
// warning until the viewer taps. Like Obscurer, the model runs on our own
// box (the face-blur sidecar is the natural home), so photos never leave
// the server, and a detector error must not block the upload.
type NudityDetector interface {
	IsNude(ctx context.Context, jpeg []byte) (bool, error)
}
