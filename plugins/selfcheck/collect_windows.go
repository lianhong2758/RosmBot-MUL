package selfcheck

import (
	"context"
	"encoding/json"
	"golang.org/x/sys/windows"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func hide(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true} }

// 仅查询报表字段，避免读取设备标识和文件路径。
const query = `
[Console]::OutputEncoding = [System.Text.UTF8Encoding]::new($false)
$ErrorActionPreference='SilentlyContinue'
$os=Get-CimInstance Win32_OperatingSystem -Property Caption,Version,LastBootUpTime,TotalVisibleMemorySize,FreePhysicalMemory
$chips=@(Get-CimInstance Win32_Processor -Property Name,NumberOfCores)
$cpu=$chips | Select-Object -First 1
$temp=$null
foreach($ns in 'root/LibreHardwareMonitor','root/OpenHardwareMonitor'){
 $temp=(Get-CimInstance -Namespace $ns -ClassName Sensor -Filter "SensorType='Temperature'" -Property Name,Value -ErrorAction SilentlyContinue | Where-Object {$_.Name -match '^CPU (Package|Core|Die|Tctl)' -and $_.Value -gt 0 -and $_.Value -lt 130} | Measure-Object -Property Value -Maximum).Maximum
 if($null -ne $temp){break}
}
$load=(Get-CimInstance Win32_PerfFormattedData_PerfOS_Processor -Filter "Name='_Total'" -Property PercentProcessorTime).PercentProcessorTime
$pages=Get-CimInstance Win32_PageFileUsage -Property CurrentUsage,AllocatedBaseSize
$disks=@(Get-CimInstance Win32_LogicalDisk -Filter 'DriveType=3' -Property Size,FreeSpace | ForEach-Object {
 if($_.Size -gt 0){@{Used=($_.Size-$_.FreeSpace);Total=$_.Size}}
})
$cards=@(Get-CimInstance Win32_VideoController -Property Name | ForEach-Object {if($_.Name -and $_.Name -notmatch 'Virtual Display|Remote Display|Indirect Display|虚拟显示|远程显示'){@{Name=$_.Name}}})
@{
 OS=($os.Caption+' '+$os.Version)
 Uptime=[long]((Get-Date)-$os.LastBootUpTime).TotalSeconds
 CPU=$cpu.Name
 Cores=($chips|Measure-Object -Property NumberOfCores -Sum).Sum
 Temperature=$temp
 RSS=(Get-Process -Id BOTPID).WorkingSet64
 Load=$load
 RAM=@{Total=($os.TotalVisibleMemorySize*1KB);Used=(($os.TotalVisibleMemorySize-$os.FreePhysicalMemory)*1KB)}
 Swap=@{Total=(($pages|Measure-Object -Property AllocatedBaseSize -Sum).Sum*1MB);Used=(($pages|Measure-Object -Property CurrentUsage -Sum).Sum*1MB)}
 Disks=$disks
 GPUs=$cards
} | ConvertTo-Json -Depth 4 -Compress
`

func collect(ctx context.Context) snapshot {
	cmd := exec.CommandContext(ctx, "powershell.exe", "-NoLogo", "-NoProfile", "-NonInteractive", "-Command", strings.ReplaceAll(query, "BOTPID", strconv.Itoa(os.Getpid())))
	hide(cmd)
	var s snapshot
	if data, err := cmd.Output(); err == nil {
		_ = json.Unmarshal(data, &s)
	}
	return s
}

func processCPU() time.Duration {
	var start, end, kernel, user windows.Filetime
	if windows.GetProcessTimes(windows.CurrentProcess(), &start, &end, &kernel, &user) != nil {
		return -1
	}
	ticks := func(t windows.Filetime) uint64 { return uint64(t.HighDateTime)<<32 | uint64(t.LowDateTime) }
	return time.Duration(ticks(kernel)+ticks(user)) * 100
}
