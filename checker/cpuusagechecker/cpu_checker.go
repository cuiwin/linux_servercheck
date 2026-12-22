package cpuusagechecker

import (
	"bufio"
	"fmt"
	"log"
	"os/exec"
	"sort"
	"strconv"
	"strings"

	"github.com/cuiwin/linux_server_check/config"
)

// CpuUsage 保存 CPU 使用率各维度的百分比数据。
type CpuUsage struct {
	Total   float64
	User    float64
	System  float64
	Nice    float64
	Idle    float64
	Iowait  float64
	Hardirq float64
	Softirq float64
	Steal   float64
}

// ProcCpuUsage 单个进程的 CPU 占用情况。
type ProcCpuUsage struct {
	PID        int     // 进程号
	Name       string  // 进程名
	CPUPercent float64 // CPU 占用百分比
}

// CpuDetail 是 CPU 使用率检查的完整结果。
type CpuDetail struct {
	CpuUsage    CpuUsage
	Status      string         // info / warning
	Desc        string         // 综合描述
	TopCPUProcs []ProcCpuUsage // CPU 占用最高的前 5 个进程
}

// 来自 top 命令，获取 CPU 使用率。
func getCpuPercent() (CpuUsage, error) {
	var cpuUsage CpuUsage
	// 示例输出： 0.0 us,  0.0 sy,  0.0 ni,100.0 id,  0.0 wa,  0.0 hi,  0.0 si,  0.0 st
	cmd := exec.Command("sh", "-c", "top -bn 1  | grep Cpu | awk -F':' '{print $2}'")
	output, err := cmd.CombinedOutput()
	if err != nil {
		log.Fatalf("Error executing top command: %v", err)
		return cpuUsage, err
	}

	outputStr := string(output)
	cpuUsage = parseCpuLine(outputStr)
	return cpuUsage, nil
}

// 解析 top 命令输出的 CPU 使用率行。
func parseCpuLine(line string) CpuUsage {
	parts := strings.Split(line, ",")

	usageMap := make(map[string]float64)

	for _, part := range parts {
		part = strings.TrimSpace(part)
		values := strings.Fields(part)
		if len(values) == 2 {
			value, err := strconv.ParseFloat(values[0], 64)
			if err != nil {
				fmt.Printf("Error parsing value: %v\n", err)
			}
			usageMap[values[1]] = value
		}
	}

	var cpuUsage CpuUsage
	cpuUsage.User = usageMap["us"]
	cpuUsage.System = usageMap["sy"]
	cpuUsage.Nice = usageMap["ni"]
	cpuUsage.Iowait = usageMap["wa"]
	cpuUsage.Hardirq = usageMap["hi"]
	cpuUsage.Idle = usageMap["id"]
	cpuUsage.Steal = usageMap["st"]
	cpuUsage.Softirq = usageMap["si"]
	cpuUsage.Total = 100 - usageMap["id"]

	return cpuUsage
}

// topCPUProcesses 采集当前 CPU 占用最高的前 5 个进程。
func topCPUProcesses() []ProcCpuUsage {
	cmd := exec.Command("sh", "-c", "ps -eo pid,pcpu,comm")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil
	}

	var list []ProcCpuUsage
	scanner := bufio.NewScanner(strings.NewReader(string(out)))
	first := true
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if first {
			// 跳过表头 PID %CPU COMMAND
			first = false
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 3 {
			continue
		}
		pid, err := strconv.Atoi(fields[0])
		if err != nil {
			continue
		}
		pcpu, err := strconv.ParseFloat(fields[1], 64)
		if err != nil {
			continue
		}
		list = append(list, ProcCpuUsage{
			PID:        pid,
			Name:       strings.Join(fields[2:], " "),
			CPUPercent: pcpu,
		})
	}

	sort.Slice(list, func(i, j int) bool {
		if list[i].CPUPercent != list[j].CPUPercent {
			return list[i].CPUPercent > list[j].CPUPercent
		}
		return list[i].PID < list[j].PID
	})
	if len(list) > 5 {
		list = list[:5]
	}
	return list
}

// CpuChecker 结构体定义。
type CpuChecker struct {
	// AlwaysTopProcs 无论是否触发阈值都采集进程 TOP N。
	// TUI 仪表盘需要始终展示 CPU 热点，命令行报告仍保持按阈值触发。
	AlwaysTopProcs bool
}

// GetDetail 获取 CPU 使用率详情。
func (c *CpuChecker) GetDetail() (CpuDetail, error) {
	retCpuUsage, err := getCpuPercent()
	if err != nil {
		fmt.Println("获取 CPU 使用率失败:", err)
		return CpuDetail{}, err
	}

	// CPU 使用情况评估。
	cpuStatus := "info"
	var cpuIssues []string

	if retCpuUsage.Softirq >= config.CpuSoftirqPercent {
		cpuStatus = "warning"
		cpuIssues = append(cpuIssues, "系统软中断偏高")
	}

	if retCpuUsage.Hardirq >= config.CpuHardirqPercent {
		cpuStatus = "warning"
		cpuIssues = append(cpuIssues, "系统硬中断偏高")
	}

	if retCpuUsage.Iowait >= config.CpuIowaitPercent {
		cpuStatus = "warning"
		cpuIssues = append(cpuIssues, "IO 使用率偏高")
	}

	if retCpuUsage.Total >= config.CpuUsagePercent {
		cpuStatus = "warning"
		cpuIssues = append(cpuIssues, "CPU 使用率偏高")
	}

	if retCpuUsage.User >= config.CpuUserPercent {
		cpuStatus = "warning"
		cpuIssues = append(cpuIssues, fmt.Sprintf("用户态 CPU 使用率偏高(%.1f%%)", retCpuUsage.User))
	}

	if retCpuUsage.System >= config.CpuSystemPercent {
		cpuStatus = "warning"
		cpuIssues = append(cpuIssues, fmt.Sprintf("内核态 CPU 使用率偏高(%.1f%%)", retCpuUsage.System))
	}

	// CPU 阈值触发时或 AlwaysTopProcs 开启时，采集占用最高的进程。
	var topProcs []ProcCpuUsage
	if cpuStatus != "info" || c.AlwaysTopProcs {
		topProcs = topCPUProcesses()
	}

	cpuDesc := "CPU 使用率正常"
	if len(cpuIssues) > 0 {
		cpuDesc = strings.Join(cpuIssues, ";")
	}

	detail := CpuDetail{
		CpuUsage:    retCpuUsage,
		Status:      cpuStatus,
		Desc:        cpuDesc,
		TopCPUProcs: topProcs,
	}
	return detail, nil
}

// PrintDetail 将 CpuDetail 格式化为字符串数组，用于 CSV/表格输出。
func (c *CpuChecker) PrintDetail(detail CpuDetail) []string {
	return []string{
		strconv.FormatFloat(detail.CpuUsage.Total, 'f', 2, 64),
		strconv.FormatFloat(detail.CpuUsage.User, 'f', 2, 64),
		strconv.FormatFloat(detail.CpuUsage.System, 'f', 2, 64),
		strconv.FormatFloat(detail.CpuUsage.Nice, 'f', 2, 64),
		strconv.FormatFloat(detail.CpuUsage.Idle, 'f', 2, 64),
		strconv.FormatFloat(detail.CpuUsage.Iowait, 'f', 2, 64),
		strconv.FormatFloat(detail.CpuUsage.Hardirq, 'f', 2, 64),
		strconv.FormatFloat(detail.CpuUsage.Softirq, 'f', 2, 64),
		strconv.FormatFloat(detail.CpuUsage.Steal, 'f', 2, 64),
		detail.Status,
		detail.Desc,
	}
}

// PrintTopCPUProcs 输出 CPU 占用 TOP5 进程，每行：PID、名称、CPU%。
func (c *CpuChecker) PrintTopCPUProcs(detail CpuDetail) [][]string {
	rows := make([][]string, 0, len(detail.TopCPUProcs))
	for _, p := range detail.TopCPUProcs {
		rows = append(rows, []string{
			strconv.Itoa(p.PID),
			p.Name,
			strconv.FormatFloat(p.CPUPercent, 'f', 1, 64),
		})
	}
	return rows
}
