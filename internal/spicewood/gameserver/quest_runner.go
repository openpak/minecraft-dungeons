package gameserver

import (
	"github.com/openpak/minecraft-dungeons/internal/ue5"
)

// Static odd NetGUIDs for /Game/Spicewood/Quests/BP_QuestRunner (inherits
// /Script/Dungeons.QuestRunner, verified in AssetRegistry.bin and main.elf 0x54609c0).
const (
	guidPkgQuestRunner uint64 = 241
	guidCDOQuestRunner uint64 = 243

	// Dynamic even NetGUID for the shared session BP_QuestRunner_C actor
	// (strictly disjoint from per-player hero/inv GUIDs 4..260 and mob/chest/NPC GUIDs >= 4000).
	guidQuestRunner uint64 = 3000
)

func init() {
	staticNetGUIDDefs[guidPkgQuestRunner] = ue5.NetGUIDExport{
		GUID:      guidPkgQuestRunner,
		OuterGUID: 0,
		Path:      "/Game/Spicewood/Quests/BP_QuestRunner",
	}
	staticNetGUIDDefs[guidCDOQuestRunner] = ue5.NetGUIDExport{
		GUID:      guidCDOQuestRunner,
		OuterGUID: guidPkgQuestRunner,
		Path:      "Default__BP_QuestRunner_C",
	}
}

// spawnQuestRunnerOnPeer spawns the session's shared BP_QuestRunner_C actor
// on peer and replicates ReplicatedQuests, ReplicatedTasks, and
// PlayerFocusedQuests so UQuestRunnerProxySubsystem populates the live SWUI
// quest tracker widget with real objectives from DT_QuestLibraries.json.
func (s *session) spawnQuestRunnerOnPeer(peer *cleanPeer) {
	s.mu.Lock()
	if !peer.worldSpawned {
		s.mu.Unlock()
		return
	}
	if _, already := peer.actorChByGUID[guidQuestRunner]; already {
		s.mu.Unlock()
		s.syncQuestRunnerToPeer(peer)
		return
	}
	gsCh, ok := peer.actorChByGUID[guidGameState]
	if !ok {
		s.mu.Unlock()
		return
	}
	exports := peer.collectExportsLocked(guidPkgQuestRunner, guidCDOQuestRunner)
	qrCh := peer.allocActorChannelLocked(guidQuestRunner)
	openSeq := peer.nextChSeqLocked(qrCh)
	focused := s.collectFocusedQuestsLocked()
	qEntries, tEntries, qRepKey, tRepKey := s.buildQuestReplicationLocked()
	qSeq := peer.nextChSeqLocked(qrCh)
	tSeq := peer.nextChSeqLocked(qrCh)
	s.mu.Unlock()

	if len(exports) > 0 {
		s.sendNetGUIDExports(peer, gsCh, exports)
	}

	rw := ue5.NewRepWriter()
	rw.WriteRole(ue5.RepActorRemoteRole, ue5.RoleSimulatedProxy)
	rw.WriteRole(ue5.RepActorRole, ue5.RoleAuthority)
	if len(focused) > 0 {
		rw.WritePlayerFocusedQuests(ue5.RepQuestRunnerPlayerFocusedQuests, focused)
	}
	repData, repBits := rw.Finish()
	s.sendBunch(peer, ue5.BuildActorOpenBunch(qrCh, openSeq, nil, ue5.NewActorParams{
		ActorGUID:     guidQuestRunner,
		ArchetypeGUID: guidCDOQuestRunner,
		LevelGUID:     0,
	}, repData, repBits))

	if len(qEntries) > 0 {
		qPayload, qBits := ue5.BuildQuestReplicationDeltaPayload(qRepKey, qEntries)
		s.sendBunch(peer, ue5.BuildActorCustomDeltaBunch(qrCh, qSeq, nil, ue5.FieldQuestRunnerReplicatedQuests, ue5.QuestRunnerMaxNetFieldIndex, qPayload, qBits))
	}
	if len(tEntries) > 0 {
		tPayload, tBits := ue5.BuildTaskReplicationDeltaPayload(tRepKey, tEntries)
		s.sendBunch(peer, ue5.BuildActorCustomDeltaBunch(qrCh, tSeq, nil, ue5.FieldQuestRunnerReplicatedTasks, ue5.QuestRunnerMaxNetFieldIndex, tPayload, tBits))
	}
}

// syncQuestRunnerToPeer pushes updated ReplicatedQuests, ReplicatedTasks, and
// PlayerFocusedQuests to peer.
func (s *session) syncQuestRunnerToPeer(peer *cleanPeer) {
	s.mu.Lock()
	qrCh, ok := peer.actorChByGUID[guidQuestRunner]
	if !ok || !peer.worldSpawned {
		s.mu.Unlock()
		return
	}
	s.questRepKey++
	focused := s.collectFocusedQuestsLocked()
	qEntries, tEntries, qRepKey, tRepKey := s.buildQuestReplicationLocked()
	qSeq := peer.nextChSeqLocked(qrCh)
	tSeq := peer.nextChSeqLocked(qrCh)
	fSeq := peer.nextChSeqLocked(qrCh)
	s.mu.Unlock()

	if len(qEntries) > 0 {
		qPayload, qBits := ue5.BuildQuestReplicationDeltaPayload(qRepKey, qEntries)
		s.sendBunch(peer, ue5.BuildActorCustomDeltaBunch(qrCh, qSeq, nil, ue5.FieldQuestRunnerReplicatedQuests, ue5.QuestRunnerMaxNetFieldIndex, qPayload, qBits))
	}
	if len(tEntries) > 0 {
		tPayload, tBits := ue5.BuildTaskReplicationDeltaPayload(tRepKey, tEntries)
		s.sendBunch(peer, ue5.BuildActorCustomDeltaBunch(qrCh, tSeq, nil, ue5.FieldQuestRunnerReplicatedTasks, ue5.QuestRunnerMaxNetFieldIndex, tPayload, tBits))
	}
	rw := ue5.NewRepWriter()
	rw.WritePlayerFocusedQuests(ue5.RepQuestRunnerPlayerFocusedQuests, focused)
	fData, fBits := rw.Finish()
	s.sendBunch(peer, ue5.BuildActorUpdateBunch(qrCh, fSeq, nil, fData, fBits))
}

func (s *session) broadcastQuestRunnerUpdate() {
	s.mu.Lock()
	peers := make([]*cleanPeer, 0, len(s.peers))
	for _, p := range s.peers {
		if p.worldSpawned {
			peers = append(peers, p)
		}
	}
	s.mu.Unlock()
	for _, p := range peers {
		s.syncQuestRunnerToPeer(p)
	}
}

func (s *session) collectFocusedQuestsLocked() []ue5.FocusedQuestEntry {
	var out []ue5.FocusedQuestEntry
	for _, p := range s.peers {
		if !p.worldSpawned || p.playerStateGUID == 0 {
			continue
		}
		qid := p.activeQuestID
		if qid == "" {
			qid = firstIncompleteQuestIDLocked(p)
			p.activeQuestID = qid
		}
		if qid != "" {
			out = append(out, ue5.FocusedQuestEntry{
				PlayerStateGUID: p.playerStateGUID,
				QuestID:         qid,
			})
		}
	}
	return out
}

func (s *session) buildQuestReplicationLocked() ([]ue5.QuestReplicationEntry, []ue5.TaskReplicationEntry, int32, int32) {
	if s.questRepKey <= 0 {
		s.questRepKey = 1
	}
	// Aggregate completed quests & kill progress across the party (co-op shared progression).
	completed := map[string]bool{}
	killsByArea := map[string]int{}
	chestsByArea := map[string]int{}
	activeID := ""
	for _, p := range s.peers {
		if !p.worldSpawned {
			continue
		}
		for _, id := range p.completedQuests {
			completed[id] = true
		}
		for area, k := range p.questKills {
			if k > killsByArea[area] {
				killsByArea[area] = k
			}
		}
		for area, c := range p.questChests {
			if c > chestsByArea[area] {
				chestsByArea[area] = c
			}
		}
		if activeID == "" && p.activeQuestID != "" {
			activeID = p.activeQuestID
		}
	}

	qEntries := make([]ue5.QuestReplicationEntry, 0, len(worldQuests))
	tEntries := make([]ue5.TaskReplicationEntry, 0, len(worldQuests))
	for i, q := range worldQuests {
		state := ue5.QuestStateAvailable
		taskState := ue5.QuestTaskStateNotSet
		prog := uint8(0)
		if completed[q.ID] {
			state = ue5.QuestStateCompleted
			taskState = ue5.QuestTaskStateCompleted
			if q.TargetKills > 0 {
				prog = uint8(min(q.TargetKills, 127))
			} else if q.TargetChests > 0 {
				prog = uint8(min(q.TargetChests, 127))
			} else {
				prog = 1
			}
		} else if q.ID == activeID || (activeID == "" && i == 0) {
			state = ue5.QuestStateActive
			taskState = ue5.QuestTaskStateActive
			if q.TargetKills > 0 {
				prog = uint8(min(killsByArea[q.AreaTag], 127))
			} else if q.TargetChests > 0 {
				prog = uint8(min(chestsByArea[q.AreaTag], 127))
			}
		}
		qEntries = append(qEntries, ue5.QuestReplicationEntry{
			ElementID:    int32(i + 1),
			QuestIdIndex: q.LibraryIndex,
			State:        state,
		})
		if taskState != ue5.QuestTaskStateNotSet {
			tEntries = append(tEntries, ue5.TaskReplicationEntry{
				ElementID:          int32(i + 1),
				TaskIdIndex:        q.TaskIndex,
				CompletedTaskCount: prog,
				State:              taskState,
			})
		}
	}
	return qEntries, tEntries, s.questRepKey, s.questRepKey
}
