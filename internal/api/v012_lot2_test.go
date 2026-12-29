package api

import (
	"fmt"
	"testing"
)

func TestInboxTriageAndDismissedState(t *testing.T) {
	f := newFixture(t)

	// Initially both episodes of subscribed podcast 1 are in the inbox.
	inbox := f.call("GET", "/episodes?inbox=true", "", 200)
	if inbox["total"].(float64) != 2 {
		t.Fatalf("initial inbox total = %v, want 2", inbox["total"])
	}

	// Invalid query combinations fail with 400.
	f.call("GET", "/episodes?inbox=true&dismissed=true", "", 400)
	f.call("GET", "/episodes?inbox=maybe", "", 400)
	f.call("GET", "/episodes?dismissed=maybe", "", 400)

	// Queue f.ep -> leaves inbox.
	f.call("POST", "/queue", fmt.Sprintf(`{"episode_id":%d}`, f.ep), 204)
	inbox = f.call("GET", "/episodes?inbox=true", "", 200)
	if inbox["total"].(float64) != 1 {
		t.Fatalf("inbox after enqueue = %v, want 1", inbox["total"])
	}

	// Dismiss f.ep -> sets dismissed=true, removes from queue, keeps audio downloaded and listening=unplayed.
	ep := f.call("POST", f.path("/episodes/%d/dismiss", f.ep), "", 200)
	if ep["dismissed"] != true || ep["queued"] != false || ep["listening"] != "unplayed" || ep["state"] != "downloaded" {
		t.Fatalf("after dismiss: %+v", ep)
	}

	// Must NOT pollute played history or listening stats!
	played := f.call("GET", "/episodes?listening=played", "", 200)
	if played["total"].(float64) != 0 {
		t.Fatalf("dismissed episode polluted played history: total=%v", played["total"])
	}
	stats := f.call("GET", "/stats?period=all", "", 200)
	if stats["listened_seconds"] != float64(0) || stats["all_time_finished"] != float64(0) {
		t.Fatalf("dismissed episode polluted stats: %+v", stats)
	}

	// Hidden from unplayed global feed (used by Home), still visible on podcast detail & dismissed list.
	homeFeed := f.call("GET", "/episodes?listening=unplayed&subscribed=true", "", 200)
	if homeFeed["total"].(float64) != 1 {
		t.Fatalf("unplayed global feed should exclude dismissed: total=%v, want 1", homeFeed["total"])
	}
	// The favorites feed keeps what was dismissed: the inbox is the only thing that was sorted.
	f.call("POST", "/podcasts/1/favorite", "", 200)
	favorites := f.call("GET", "/episodes?listening=unplayed&favorite=true", "", 200)
	if favorites["total"].(float64) != 2 {
		t.Fatalf("favorites feed should keep dismissed episodes: total=%v, want 2", favorites["total"])
	}
	podEps := f.call("GET", "/episodes?podcast_id=1", "", 200)
	if podEps["total"].(float64) != 2 {
		t.Fatalf("podcast page should still show dismissed episodes: total=%v, want 2", podEps["total"])
	}
	dismissed := f.call("GET", "/episodes?dismissed=true", "", 200)
	if dismissed["total"].(float64) != 1 {
		t.Fatalf("dismissed list total = %v, want 1", dismissed["total"])
	}

	// Member bob is unaffected by alice's dismissal and can dismiss independently.
	f.user = f.member
	bobInbox := f.call("GET", "/episodes?inbox=true", "", 200)
	if bobInbox["total"].(float64) != 2 {
		t.Fatalf("bob inbox affected by alice dismissal: total=%v, want 2", bobInbox["total"])
	}
	bobEp := f.call("POST", f.path("/episodes/%d/dismiss", f.ep), "", 200)
	if bobEp["dismissed"] != true {
		t.Fatalf("bob could not dismiss episode: %+v", bobEp)
	}

	// Restoring via DELETE /episodes/{id}/dismiss returns episode to inbox.
	f.user = f.admin
	ep = f.call("DELETE", f.path("/episodes/%d/dismiss", f.ep), "", 200)
	if ep["dismissed"] != false {
		t.Fatalf("after undismiss: dismissed=%v", ep["dismissed"])
	}
	inbox = f.call("GET", "/episodes?inbox=true", "", 200)
	if inbox["total"].(float64) != 2 {
		t.Fatalf("inbox after restore = %v, want 2", inbox["total"])
	}

	// Batch dismiss + auto-undismiss when enqueued.
	b := f.call("POST", "/episodes/batch", fmt.Sprintf(`{"episode_ids":[%d],"action":"dismiss"}`, f.ep), 200)
	if b["updated"] != float64(1) {
		t.Fatalf("batch dismiss updated = %v, want 1", b["updated"])
	}
	f.call("POST", "/queue", fmt.Sprintf(`{"episode_id":%d}`, f.ep), 204)
	ep = f.call("GET", f.path("/episodes/%d", f.ep), "", 200)
	if ep["dismissed"] != false || ep["queued"] != true {
		t.Fatalf("enqueueing a dismissed episode should auto-undismiss it: %+v", ep)
	}

	// Batch dismiss + auto-undismiss when playback starts.
	f.call("POST", "/episodes/batch", fmt.Sprintf(`{"episode_ids":[%d],"action":"dismiss"}`, f.ep), 200)
	f.call("PUT", f.path("/episodes/%d/progress", f.ep), `{"position_seconds":30,"duration_seconds":100,"played":false}`, 200)
	ep = f.call("GET", f.path("/episodes/%d", f.ep), "", 200)
	if ep["dismissed"] != false {
		t.Fatalf("playing a dismissed episode should auto-undismiss it: %+v", ep)
	}

	// Dismiss-all empties inbox without affecting played history or stats.
	res := f.call("POST", "/episodes/inbox/dismiss-all", "", 200)
	if res["dismissed"].(float64) < 1 {
		t.Fatalf("dismiss-all dismissed = %v, want >= 1", res["dismissed"])
	}
	inbox = f.call("GET", "/episodes?inbox=true", "", 200)
	if inbox["total"].(float64) != 0 {
		t.Fatalf("inbox after dismiss-all = %v, want 0", inbox["total"])
	}

	// since_days validation rejects out-of-range values.
	f.call("GET", "/episodes?inbox=true&since_days=-1", "", 400)
	f.call("POST", "/episodes/inbox/dismiss-all?since_days=9999", "", 400)
}
