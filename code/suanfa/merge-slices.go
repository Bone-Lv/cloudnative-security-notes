package main

func merge(nums1 []int, m int, nums2 []int, n int) {
	tem := make([]int, m+n)
	// 先判断数组长度,根据情况进行return
	if (m == 0 && n == 0) || n == 0 {
		return
	} else if m == 0 {
		copy(nums1, nums2)
		return
	}
	// 留下来的数组都是有长度的
	// 定义一个数组用来装数据最后再赋值给nums1
	idx, i, j := 0, 0, 0
	for i < m && j < n {
		if nums1[i] <= nums2[j] {
			tem[idx] = nums1[i]
			i++
		} else {
			tem[idx] = nums2[j]
			j++
		}
		idx++
	}
	// 循环结束其中一个值应该到达边界
	if i < m {
		for _, item := range nums1[i:m] {
			tem[idx] = item
			idx++
		}
	} else {
		for _, item := range nums2[j:n] {
			tem[idx] = item
			idx++
		}
	}
	copy(nums1, tem)
}

/*
func merge(nums1 []int, m int, nums2 []int, n int) {
    // p1 指向 nums1 中有效元素的最后一个
    p1 := m - 1
    // p2 指向 nums2 中最后一个元素
    p2 := n - 1
    // p 指向合并后数组的最后一个位置（即写入位置）
    p := m + n - 1

    // 当两个数组都有元素未处理时，进行比较和放置
    for p1 >= 0 && p2 >= 0 {
        // 比较两个指针指向的元素，将较大的放入 nums1[p]
        if nums1[p1] > nums2[p2] {
            nums1[p] = nums1[p1]
            p1-- // 移动 p1 指针
        } else {
            nums1[p] = nums2[p2]
            p2-- // 移动 p2 指针
        }
        p-- // 移动写入指针
    }

    // 循环结束后，如果 p2 >= 0，说明 nums2 中还有元素未处理（这些元素是最小的）
    // 需要将它们拷贝到 nums1 的前面。如果 p1 >= 0，则 nums1 剩余元素已在原位，无需操作。
    // 此时 p 指针的位置正好是 p2 指针的位置（因为每次循环 p 和较大的指针一起减1，若p1先减完，p就跟着p2走，等等，让我再想一下。实际上，循环结束时p = p1 + p2 + 1，如果p1=-1，则p=p2。所以可以直接用p和p2）。
    // 更简单的理解是：只要p2>=0，就把nums2[p2]放到nums1[p]，然后都减1。
    for p2 >= 0 {
        nums1[p] = nums2[p2]
        p2--
        p--
    }
}
*/
