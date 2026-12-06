-- rex-reply: answer the last Claude Code reply in a side pane.
-- Usage in init.lua: require("rex-reply").setup{ bin = "/path/to/rex-reply", key = "cmd+shift+r" }
local M = {}

local LABEL = "rex-reply"
local TERMINAL = "com.superlogical.terminal"

local function find_pane(session_id)
  local blocks = rex.session.list_blocks{ session_id = session_id } or {}
  for _, b in ipairs(blocks.blocks or blocks) do
    if b.label == LABEL then return b.block_id or b.id end
  end
end

function M.setup(opts)
  opts = opts or {}
  local bin = opts.bin or "rex-reply"
  local key = opts.key
  if key == nil then key = "cmd+shift+r" end
  local extra = opts.args or {}

  rex.action{
    name = "reply_open",
    title = "Reply: Answer the Agent's Last Message",
    run = function(ctx)
      -- Pressing the key again in the answer pane closes it.
      local ok, existing = pcall(find_pane, ctx.session_id)
      if ok and existing then
        rex.block.call(TERMINAL, "write", { block_id = existing, data = "\3" })
        return { open = false }
      end
      local command = { bin, "tui", "--target", ctx.block_id }
      for _, a in ipairs(extra) do command[#command + 1] = a end
      local _, err = rex.session.new_split{
        anchor_id = ctx.block_id,
        direction = "horizontal",
        side = "after",
        ratio = opts.ratio or 0.55,
        focus = true,
        layout = { block = {
          flavor = "com.superlogical.terminal.shell",
          label = LABEL,
          options = { command = command },
        } },
      }
      if err then error(err, 0) end
      return { open = true }
    end,
  }

  if key then rex.bind(key, "reply_open") end
end

return M
