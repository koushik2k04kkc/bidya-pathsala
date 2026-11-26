const authHeaders = () => ({
    'Content-Type': 'application/json',
    'Authorization': `Bearer ${localStorage.getItem('bidya_auth_token') || ''}`
});

async function loadStudents(search = '') {
    const url = search ? `/api/students?search=${encodeURIComponent(search)}` : '/api/students';
    const res = await fetch(url, { headers: authHeaders() });
    const data = await res.json();
    const tbody = document.getElementById('studentsTableBody');
    tbody.innerHTML = '';

    (data.students || []).forEach(st => {
        const tr = document.createElement('tr');
        tr.innerHTML = `
            <td>${st.id}</td>
            <td>${st.user ? st.user.name : '-'}</td>
            <td>${st.roll_number}</td>
            <td>${st.user ? st.user.email : '-'}</td>
            <td>${st.guardian_name || '-'} (${st.guardian_phone || '-'})</td>
            <td><button onclick="deleteStudent(${st.id})">Deactivate</button></td>
        `;
        tbody.appendChild(tr);
    });
}

async function deleteStudent(id) {
    if (!confirm('Deactivate this student?')) return;
    const res = await fetch(`/api/students/${id}`, {
        method: 'DELETE',
        headers: authHeaders()
    });
    if (res.ok) loadStudents();
}

document.getElementById('studentForm')?.addEventListener('submit', async (e) => {
    e.preventDefault();
    const payload = {
        name: document.getElementById('stName').value,
        email: document.getElementById('stEmail').value,
        password: document.getElementById('stPassword').value,
        roll_number: document.getElementById('stRoll').value,
        class_id: parseInt(document.getElementById('stClassId').value, 10),
        section_id: parseInt(document.getElementById('stSectionId').value, 10),
        guardian_name: document.getElementById('stGuardianName').value,
        guardian_phone: document.getElementById('stGuardianPhone').value
    };

    const res = await fetch('/api/students', {
        method: 'POST',
        headers: authHeaders(),
        body: JSON.stringify(payload)
    });
    const data = await res.json();
    const msg = document.getElementById('studentMsg');
    if (res.ok) {
        msg.textContent = 'Student enrolled successfully!';
        e.target.reset();
        loadStudents();
    } else {
        msg.textContent = data.error || 'Failed to add student';
    }
});

document.getElementById('studentSearch')?.addEventListener('input', (e) => {
    loadStudents(e.target.value);
});

loadStudents();