package gameserver

import (
	"math"
)

type questDefinition struct {
	ID            string // Retail DT_QuestLibraries.json id (e.g. "CA00", "CA01", "TOa1_S01_A")
	LibraryIndex  uint8  // 0-based index across DT_QuestLibraries.json (44 quests: CA01=0, CA00=8, TOa1_S01_A=39)
	RootTaskIndex uint16 // Root Sequence01 pre-order task index in DT_QuestLibraries.json (926 total nodes)
	TaskIndex     uint16 // Primary UI-visible subgoal task index in DT_QuestLibraries.json
	Title         string
	AreaTag       string
	TargetKills   int
	TargetBossTag string
	TargetChests  int
	XPReward      float32
	EmeraldReward float32
	SpringReward  float32
	DropRare      bool
}

// worldQuests maps our authoritative progression chain to real Switch v1.2.2.0
// DT_QuestLibraries.json quest IDs and verified pre-order node indices
// (ForEachTaskRecursive 0x48a8660: 44 quests, 926 nodes) so BP_QuestRunner_C
// passes BeginPlay/CheckTasksReplicated and displays authentic titles and
// progress directly on the Switch HUD.
var worldQuests = []questDefinition{
	{
		ID: "CA00", LibraryIndex: 8, RootTaskIndex: 211, TaskIndex: 215, Title: "Escape from Camp",
		AreaTag: "SW.Area.Camp", TargetKills: 3,
		XPReward: 100, EmeraldReward: 50, SpringReward: 3, DropRare: true,
	},
	{
		ID: "TOa1_S01_A", LibraryIndex: 39, RootTaskIndex: 899, TaskIndex: 901, Title: "The Merchant",
		AreaTag: "SW.Area.Camp", TargetChests: 1,
		XPReward: 60, EmeraldReward: 35, SpringReward: 2,
	},
	{
		ID: "CA01", LibraryIndex: 0, RootTaskIndex: 0, TaskIndex: 2, Title: "Plains A1: Core Quest",
		AreaTag: "SW.Area.Plains.A1", TargetKills: 4,
		XPReward: 160, EmeraldReward: 85, SpringReward: 4, DropRare: true,
	},
	{
		ID: "PLa2_S15_A", LibraryIndex: 32, RootTaskIndex: 732, TaskIndex: 736, Title: "Supply Raid",
		AreaTag: "SW.Area.Plains.A2", TargetKills: 4,
		XPReward: 180, EmeraldReward: 100, SpringReward: 5, DropRare: true,
	},
	{
		ID: "FOa1_S10_A", LibraryIndex: 24, RootTaskIndex: 526, TaskIndex: 527, Title: "The Cleric's Apprentice",
		AreaTag: "SW.Area.Forest.A1", TargetBossTag: "SW.Mob.Monstrosity.Moss",
		XPReward: 250, EmeraldReward: 150, SpringReward: 8, DropRare: true,
	},
	{
		ID: "DEa1_S12_A", LibraryIndex: 25, RootTaskIndex: 535, TaskIndex: 536, Title: "Fortress Halls",
		AreaTag: "SW.Area.Desert.A1.FortHalls", TargetBossTag: "SW.Mob.SupremeEvoker",
		XPReward: 350, EmeraldReward: 200, SpringReward: 10, DropRare: true,
	},
}

func hasCompletedQuestLocked(peer *cleanPeer, questID string) bool {
	for _, id := range peer.completedQuests {
		if id == questID {
			return true
		}
	}
	return false
}

func firstIncompleteQuestIDLocked(peer *cleanPeer) string {
	for _, q := range worldQuests {
		if !hasCompletedQuestLocked(peer, q.ID) {
			return q.ID
		}
	}
	if len(worldQuests) > 0 {
		return worldQuests[0].ID
	}
	return ""
}

func completeQuestLocked(peer *cleanPeer, q questDefinition) (leveledUp bool, droppedItem string) {
	peer.completedQuests = append(peer.completedQuests, q.ID)
	leveledUp = grantHeroXPLocked(peer, q.XPReward)
	peer.heroEmeralds = float32(math.Min(999999, float64(peer.heroEmeralds+q.EmeraldReward)))
	peer.heroSpringStones = float32(math.Min(999, float64(peer.heroSpringStones+q.SpringReward)))
	if q.DropRare {
		droppedItem = grantRolledLootLocked(peer, true)
	}
	peer.activeQuestID = firstIncompleteQuestIDLocked(peer)
	return leveledUp, droppedItem
}

func (s *session) onQuestMobKilled(peers []*cleanPeer, mob *mobEntity) {
	anyProgressed := false
	for _, p := range peers {
		var completed []questDefinition
		leveledUp := false
		dropped := ""
		s.mu.Lock()
		if p.questKills == nil {
			p.questKills = map[string]int{}
		}
		p.questKills[mob.AreaTag]++
		anyProgressed = true
		for _, q := range worldQuests {
			if hasCompletedQuestLocked(p, q.ID) {
				continue
			}
			if q.AreaTag != "" && q.AreaTag != mob.AreaTag {
				continue
			}
			done := false
			if q.TargetKills > 0 && p.questKills[q.AreaTag] >= q.TargetKills {
				done = true
			}
			if q.TargetBossTag != "" && mob.Arch.TypeTag == q.TargetBossTag {
				done = true
			}
			if done {
				lvl, item := completeQuestLocked(p, q)
				if lvl {
					leveledUp = true
				}
				if item != "" {
					dropped = item
				}
				completed = append(completed, q)
			}
		}
		heroPos := p.spawnPos
		s.mu.Unlock()
		for _, q := range completed {
			s.broker.log.Info("spicewood quest completed",
				"party", s.partyID, "quest", q.ID, "title", q.Title,
				"xp", q.XPReward, "emeralds", q.EmeraldReward, "item", dropped)
			s.sendHeroGameplayCue(p, cuePickupDefault, heroPos, q.XPReward)
		}
		if len(completed) > 0 {
			s.syncHeroXP(p)
			s.syncHeroCurrency(p)
			if leveledUp {
				s.syncHeroHealth(p)
			}
			if dropped != "" {
				s.sendInventorySync(p)
			}
			s.saveHeroStateAsync(p)
		}
	}
	if anyProgressed {
		s.broadcastQuestRunnerUpdate()
	}
}

func (s *session) onQuestChestOpened(peer *cleanPeer, chest *lootChestEntity) {
	var completed []questDefinition
	leveledUp := false
	dropped := ""
	s.mu.Lock()
	if peer.questChests == nil {
		peer.questChests = map[string]int{}
	}
	peer.questChests[chest.AreaTag]++
	for _, q := range worldQuests {
		if hasCompletedQuestLocked(peer, q.ID) || q.TargetChests <= 0 {
			continue
		}
		if q.AreaTag != "" && q.AreaTag != chest.AreaTag {
			continue
		}
		if peer.questChests[q.AreaTag] < q.TargetChests {
			continue
		}
		lvl, item := completeQuestLocked(peer, q)
		if lvl {
			leveledUp = true
		}
		if item != "" {
			dropped = item
		}
		completed = append(completed, q)
	}
	heroPos := peer.spawnPos
	s.mu.Unlock()
	for _, q := range completed {
		s.broker.log.Info("spicewood quest completed",
			"party", s.partyID, "quest", q.ID, "title", q.Title,
			"xp", q.XPReward, "emeralds", q.EmeraldReward)
		s.sendHeroGameplayCue(peer, cuePickupDefault, heroPos, q.XPReward)
	}
	if len(completed) > 0 {
		s.syncHeroXP(peer)
		s.syncHeroCurrency(peer)
		if leveledUp {
			s.syncHeroHealth(peer)
		}
		if dropped != "" {
			s.sendInventorySync(peer)
		}
		s.saveHeroStateAsync(peer)
	}
	s.broadcastQuestRunnerUpdate()
}

func (s *session) handleTrackOrActivateQuest(peer *cleanPeer, targetTags []string) {
	s.mu.Lock()
	chosen := firstIncompleteQuestIDLocked(peer)
	if len(targetTags) > 0 && targetTags[0] != "" {
		chosen = targetTags[0]
	}
	peer.activeQuestID = chosen
	s.mu.Unlock()
	s.broker.log.Info("spicewood quest tracked/activated",
		"party", s.partyID, "quest", chosen)
	s.broadcastQuestRunnerUpdate()
	s.saveHeroStateAsync(peer)
}
