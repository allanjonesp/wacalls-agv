export type KanbanBoard = {
  id: string;
  name: string;
  color: string;
  description: string;
  ownerId?: string;
  createdAt: number;
};

export type StageType = "open" | "won" | "lost";

export type KanbanColumn = {
  id: string;
  boardId: string;
  name: string;
  color: string;
  position: number;
  stageType: StageType;
  /** SLA da etapa em horas (0 = sem SLA). */
  slaHours?: number;
  createdAt: number;
};

export type KanbanCard = {
  id: string;
  boardId: string;
  columnId: string;
  title: string;
  description: string;
  color: string;
  position: number;
  sessionId?: string;
  chatJid?: string;
  assigneeId?: string;
  dueAt?: number;
  createdAt: number;
  updatedAt: number;
  /** Campos do funil AGV (veiculo, ano, placa, fipe, uso, plano, adesao, mensalidade, cidade, vistoria, indicadoPor). */
  fields?: Record<string, string>;
  /** Motivo escolhido ao mover para uma etapa "Perdido". */
  lostReason?: string;
  /** Quando o cartão entrou na etapa atual (segundos). Base do SLA. */
  stageAt?: number;
};

export type AutomationKind = "replied" | "answered_call" | "new_contact";

export type KanbanAutomation = {
  id: string;
  boardId: string;
  kind: AutomationKind;
  whenStageId: string;
  targetStageId: string;
  enabled: boolean;
  createdAt: number;
};

export type BoardSnapshot = {
  board: KanbanBoard;
  columns: KanbanColumn[];
  cards: KanbanCard[];
  automations?: KanbanAutomation[];
};