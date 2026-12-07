//go:build windows

package winhid

import (
	"fmt"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

var procCM_Reenumerate_DevNode = modCfgmgr.NewProc("CM_Reenumerate_DevNode")

// DevicePresent reports whether the given PnP instance id is present.
func DevicePresent(instanceID string) bool {
	dn, err := devNode(instanceID)
	if err != nil {
		return false
	}
	var status, problem uint32
	cr, _, _ := procCM_Get_DevNode_Status.Call(uintptr(unsafe.Pointer(&status)),
		uintptr(unsafe.Pointer(&problem)), uintptr(dn), 0)
	if cr != 0 {
		return false
	}
	// DN_HAS_PROBLEM (0x400) with a non-zero problem code means not working.
	if status&0x400 != 0 && problem != 0 {
		return false
	}
	return true
}

// devNode resolves an instance id to a device node handle.
func devNode(instanceID string) (uint32, error) {
	p, err := windows.UTF16PtrFromString(instanceID)
	if err != nil {
		return 0, err
	}
	var dn uint32
	if cr, _, _ := procCM_Locate_DevNodeW.Call(uintptr(unsafe.Pointer(&dn)), uintptr(unsafe.Pointer(p)), 0); cr != 0 {
		return 0, fmt.Errorf("CM_Locate_DevNode(%s): CONFIGRET %d", instanceID, cr)
	}
	return dn, nil
}

// ReenumerateDevNode asks the PnP manager to re-enumerate the device node.
func ReenumerateDevNode(instanceID string) error {
	dn, err := devNode(instanceID)
	if err != nil {
		return err
	}
	if cr, _, _ := procCM_Reenumerate_DevNode.Call(uintptr(dn), 1 /*CM_REENUMERATE_SYNCHRONOUS*/); cr != 0 {
		return fmt.Errorf("CM_Reenumerate_DevNode: CONFIGRET %d", cr)
	}
	return nil
}

func setDeviceState(instanceID string, state windows.DICS_STATE) error {
	set, err := windows.SetupDiGetClassDevsEx(nil, "", 0, windows.DIGCF_ALLCLASSES|windows.DIGCF_PRESENT, 0, "")
	if err != nil {
		return err
	}
	defer windows.SetupDiDestroyDeviceInfoList(set)

	var found *windows.DevInfoData
	for i := 0; ; i++ {
		did, err := windows.SetupDiEnumDeviceInfo(set, i)
		if err != nil {
			break
		}
		id, err := windows.SetupDiGetDeviceInstanceId(set, did)
		if err != nil {
			continue
		}
		if strings.EqualFold(id, instanceID) {
			found = did
			break
		}
	}
	if found == nil {
		return fmt.Errorf("device %s not found", instanceID)
	}
	params := windows.PropChangeParams{
		ClassInstallHeader: *windows.MakeClassInstallHeader(windows.DIF_PROPERTYCHANGE),
		StateChange:        state,
		Scope:              windows.DICS_FLAG_GLOBAL,
	}
	if err := windows.SetupDiSetClassInstallParams(set, found,
		(*windows.ClassInstallHeader)(unsafe.Pointer(&params)), uint32(unsafe.Sizeof(params))); err != nil {
		return err
	}
	defer windows.SetupDiSetClassInstallParams(set, found, nil, 0)
	return windows.SetupDiCallClassInstaller(windows.DIF_PROPERTYCHANGE, set, found)
}
