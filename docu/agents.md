# Agents on the bench

messwerk speaks MCP (Model Context Protocol, streamable HTTP) at `/mcp`. An
agent measures with the same instruments as the people on the pages, and each
sees what the other changes.

```sh
claude mcp add --transport http messwerk http://<machine>:8830/mcp
# with a password set:
claude mcp add --transport http messwerk http://<machine>:8830/mcp \
  --header "Authorization: Bearer <password>"
```

The page *Settings* shows the line for the address it was opened with. The
password stands in clear text in the agent's settings; take one that is used
nowhere else. Without it an agent may only read, like everybody else.

| Tool | Does | Password |
|---|---|---|
| `meter_read` | the next reading, or all of some seconds with min, max and mean | |
| `meter_set` | another kind of measurement or range, and the interval of curve and recordings | yes |
| `meter_record`, `meter_recordings` | starts and stops a recording; lists and reads them | to start and stop |
| `scope_read` | settings, measurements, a picture, the times of edges | |
| `scope_set` | every setting, run, single, automatic | yes |
| `logic_capture` | records digital signals and sums up each channel | yes |
| `logic_read` | waits for a capture, sums it up, gives the edges of a channel | |
| `logic_decode` | UART, I²C or SPI out of the last capture, a line per message | |
| `video_devices`, `video_photo` | what is plugged in; looks through it | |
| `video_set`, `video_record`, `video_recordings` | settings, recordings | to change |

The tools answer with numbers where a person would look at a curve. A picture
comes along only where it says more than they do.

## Taking something apart

What works well when a protocol or a circuit is unknown:

1. `video_photo` of the board under the microscope: names of the chips, test pads.
2. `meter_read` for the supply, so that nobody connects 12 V to the logic analyzer.
3. `logic_capture` on every candidate pin. The summary says which channels move,
   their shortest pulse and the usual period: a steady clock is SPI or I²C, a
   shortest pulse of 8.68 µs is a UART with 115200 baud.
4. `logic_decode` with what that suggests. Without a speed the UART decoder finds
   it out. Wrong settings show themselves by many problems in the words.
5. A trigger on the line that starts the exchange (chip select, the first byte),
   while a person presses the button whose command is wanted. Compare the messages.

An agent has no hands. It cannot move a probe, press H/P on the 6022BL or plug
anything in, and the server tells it so: it has to ask.

## How it is built

`platform/mcpx` is the frame: it names every tool as one that reads (`Read`) or
one that changes something (`Operate`), and asks for the password for the second
kind. The package `mcp` in each module is an adapter like `rpc`: it turns values
into short JSON and calls the same services. Nothing is kept between two calls,
so a restart of messwerk does not disturb an agent.
