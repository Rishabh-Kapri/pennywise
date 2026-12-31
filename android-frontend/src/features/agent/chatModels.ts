// The models the assistant can answer with. The same file as the other app's: a test compares them.

/** GET /agent/models: the owner's saved chat models the assistant may use, their default first. */
export interface AgentModel {
  provider: string;
  name: string;
  isDefault: boolean;
}

/** Also how a chat's metadata names the model it was held with. */
export const modelKey = ({ provider, name }: AgentModel) => `${provider}/${name}`;

/** The one that answers next: the picked one while it's still set up, else the owner's default. */
export const chosenModel = (models: AgentModel[], picked: string): AgentModel | undefined =>
  models.find((model) => modelKey(model) === picked) ?? models[0];

/** Without its maker, for a small button: "anthropic/claude-haiku-4.5" is "claude-haiku-4.5". */
export const shortModelName = ({ name }: AgentModel) => name.slice(name.lastIndexOf('/') + 1);
