package game

// Review is a paused, unregistered scene. Its prototype renderer is archived;
// these declarations preserve compatibility with old callers and review photo IDs.
// ReviewArg opens the review scene. Return names the scene to go back to (with
// ReturnArg) when the player is done.
type ReviewArg struct {
	Session   *Session
	Return    string
	ReturnArg any
}

// ReviewPhotoPrefix names the photos taken when a review is sent; hosts keep
// them with the review instead of sharing them.
const ReviewPhotoPrefix = "hm-review-"
