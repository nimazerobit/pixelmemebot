package session

import "testing"

func TestNewMemeFlowAndAdminEdit(t *testing.T) {
	st := NewStore()
	const uid int64 = 42

	if st.GetStep(uid) != StepNone {
		t.Fatalf("expected StepNone initially")
	}

	st.StartNewMeme(uid)
	if st.GetStep(uid) != StepMedia {
		t.Fatalf("expected StepMedia")
	}

	st.SetMedia(uid, "file123", "video")
	if st.GetStep(uid) != StepTitle {
		t.Fatalf("expected StepTitle")
	}

	st.SetTitle(uid, "My Meme")
	if st.GetStep(uid) != StepTags {
		t.Fatalf("expected StepTags")
	}

	draft := st.SetTagsAndFinish(uid, "uuid-1", []string{"a", "b", "c"})
	if st.GetStep(uid) != StepNone {
		t.Fatalf("expected StepNone after finish")
	}
	if draft.Title != "My Meme" || draft.FileID != "file123" || len(draft.Tags) != 3 {
		t.Fatalf("unexpected draft: %+v", draft)
	}

	st.SetPendingAdminEdit(uid, &AdminEditPending{UUID: "uuid-1", Mode: "title", SenderID: uid})
	if p := st.GetPendingAdminEdit(uid); p == nil || p.Mode != "title" {
		t.Fatalf("expected pending admin edit, got %+v", p)
	}
	st.ClearPendingAdminEdit(uid)
	if p := st.GetPendingAdminEdit(uid); p != nil {
		t.Fatalf("expected nil after ClearPendingAdminEdit")
	}

	st.StartVoiceConvert(uid, 999)
	if st.GetStep(uid) != StepVoiceMedia {
		t.Fatalf("expected StepVoiceMedia")
	}
	if chatID := st.GetVoiceChatID(uid); chatID != 999 {
		t.Fatalf("expected voice chatID 999, got %d", chatID)
	}
	st.Clear(uid)
	if st.GetStep(uid) != StepNone || st.GetVoiceChatID(uid) != 0 {
		t.Fatalf("expected cleared voice state")
	}
}

func BenchmarkSessionStoreConcurrent(b *testing.B) {
	st := NewStore()
	b.RunParallel(func(pb *testing.PB) {
		var uid int64 = 1
		for pb.Next() {
			uid++
			st.StartNewMeme(uid)
			st.SetMedia(uid, "file-id", "video")
			st.SetTitle(uid, "Benchmark Meme")
			st.SetTagsAndFinish(uid, "uuid", []string{"t1", "t2", "t3"})
			st.Clear(uid)
		}
	})
}
