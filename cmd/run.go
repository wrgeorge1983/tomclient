package cmd

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"tomclient/auth"
	"tomclient/tomapi"
)

// How long a job may wait for other jobs on the same device.
const runQueueWait = 60 * time.Second

var errNoResultYet = errors.New("no result yet")

var (
	runTimeout    int
	runDriver     string
	runCredential string
)

var runCmd = &cobra.Command{
	Use:   "run <device> <command>...",
	Short: "Run commands on a device and print their output",
	Long: `Run commands on a device, in order and in one session, and print their output.

The device is a name from inventory, in any case, or an IP address. With
--resolve it is a DNS name, which is looked up on this machine. A host that is
not in inventory needs --driver and --credential.

A command can change the mode for the ones after it. When a command asks for
confirmation, the next one is sent as the answer.

Output always comes from the device, never from Tom's cache, and commands are
never retried. Only output goes to stdout. With more than one command, each
output has a "### command ###" line above it.

Exit status: 0 when every command ran, 1 when not, 2 when there was no result
in time and the commands may still run.`,
	Example: `  tomclient run router1 "show version"
  tomclient run 192.0.2.1 "show clock" "show ip bgp summary"
  tomclient run router1.example.com "show clock" --resolve
  tomclient run fw1 "configure" "show template" -t 120 > template.txt
  tomclient run router1 "clear counters" "y"
  tomclient run 192.0.2.9 "show version" --driver cisco_ios --credential default`,
	Args: cobra.MinimumNArgs(2),
	ValidArgsFunction: func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		if len(args) != 0 {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		cfg, err := loadConfig()
		if err != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		cache, err := auth.LoadInventoryCache(cfg.ConfigDir, getAPIURL(cfg))
		if err != nil || cache == nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		return cache.Devices, cobra.ShellCompDirectiveNoFileComp
	},
	RunE: func(cmd *cobra.Command, args []string) error {
		cmd.SilenceUsage = true
		commands := args[1:]
		device, err := deviceTarget(args[0])
		if err != nil {
			return err
		}

		outputs, err := runCommands(client, device, commands)

		var problem *tomapi.APIError
		if errors.As(err, &problem) && problem.StatusCode == http.StatusNotFound {
			return notInInventory(args[0], device)
		}
		if err != nil {
			return fmt.Errorf("%s: %w", device, err)
		}

		printOutputs(os.Stdout, commands, outputs)
		return nil
	},
}

func runCommands(client *tomapi.Client, device string, commands []string) ([]string, error) {
	request := tomapi.SendCommandsRequest{
		Timeout:       runTimeout,
		Retries:       1,
		MaxQueueWait:  int(runQueueWait.Seconds()),
		AdapterDriver: runDriver,
		CredentialID:  runCredential,
	}
	for _, command := range commands {
		request.Commands = append(request.Commands, command)
	}

	job, err := client.SendCommands(device, request)
	if err != nil {
		return nil, err
	}

	// Tom ends the job itself by then, if it has a worker.
	deadline := time.Now().Add(runQueueWait + time.Duration(runTimeout)*time.Second + 10*time.Second)
	for !job.Finished() {
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("%w: job %s is %s", errNoResultYet, job.JobID, job.Status)
		}
		time.Sleep(250 * time.Millisecond)

		update, err := client.GetJob(job.JobID)
		if err != nil {
			return nil, fmt.Errorf("%w: job %s: %w", errNoResultYet, job.JobID, err)
		}
		job = update
	}

	if job.Status != "COMPLETE" {
		return nil, errors.New(job.FailureReason())
	}
	return job.Outputs(commands)
}

func printOutputs(out io.Writer, commands, outputs []string) {
	for i, output := range outputs {
		if len(outputs) > 1 {
			if i > 0 {
				fmt.Fprintln(out)
			}
			fmt.Fprintf(out, "### %s ###\n", commands[i])
		}
		if output = strings.TrimRight(output, "\r\n"); output != "" {
			fmt.Fprintln(out, output)
		}
	}
}

// notInInventory says what it takes to reach a device that Tom does not know.
func notInInventory(name, target string) error {
	if target != name {
		name = fmt.Sprintf("%s (%s)", name, target)
	}
	message := name + " is not in Tom's inventory; to connect to it anyway, give --driver and --credential"
	if credentials, err := client.ListCredentials(); err == nil && len(credentials) > 0 {
		message += "\nCredentials: " + strings.Join(credentials, ", ")
	}
	return errors.New(message + suggestDevices(target))
}

// suggestDevices names the devices in inventory that contain what was asked for.
func suggestDevices(name string) string {
	cfg, err := loadConfig()
	if err != nil {
		return ""
	}

	var devices []string
	if cache, err := auth.LoadInventoryCache(cfg.ConfigDir, getAPIURL(cfg)); err == nil && cache != nil {
		devices = cache.Devices
	} else if devices, err = fetchAndCacheInventory(cfg); err != nil {
		return ""
	}

	similar := similarNames(devices, name)
	if len(similar) == 0 {
		return ""
	}
	return "\nSimilar names: " + strings.Join(similar, ", ")
}

func similarNames(devices []string, name string) []string {
	var similar []string
	for _, device := range devices {
		if strings.Contains(strings.ToLower(device), strings.ToLower(name)) {
			similar = append(similar, device)
		}
		if len(similar) == 10 {
			break
		}
	}
	return similar
}

func init() {
	rootCmd.AddCommand(runCmd)

	runCmd.Flags().IntVarP(&runTimeout, "timeout", "t", 60, "Seconds the commands may take in all, including connecting")
	runCmd.Flags().StringVar(&runDriver, "driver", "", "Use this driver instead of the one in inventory, e.g. paloalto_panos")
	runCmd.Flags().StringVar(&runCredential, "credential", "", "Log in with this credential instead of the one in inventory")
}
