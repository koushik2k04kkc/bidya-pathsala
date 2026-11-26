const teacherAuthHeaders = () => ({
    'Content-Type': 'application/json',
    'Authorization': `Bearer ${localStorage.getItem('bidya_auth_token') || ''}`
});

async function loadTeachers(search = '') {
    const url = search ? `/api/teachers?search=${encodeURIComponent(search)}` : '/api/teachers';
    const res = await fetch(url, { headers: teacherAuthHeaders() });
    const data = await res.json();
    const tbody = document.getElementById('teachersTableBody');
    tbody.innerHTML = '';

    (data.teachers || []).forEach(tc => {
        const tr = document.createElement('tr');
        tr.innerHTML = `
            <td>${tc.id}</td>
            <td>${tc.user ? tc.user.name : '-'}</td>
            <td>${tc.user ? tc.user.email : '-'}</td>
            <td>${tc.phone || '-'}</td>
            <td>${tc.qualification || '-'}</td>
            <td><button onclick="deleteTeacher(${tc.id})">Deactivate</button></td>
        `;
        tbody.appendChild(tr);
    });
}

async function deleteTeacher(id) {
    if (!confirm('Deactivate this teacher?')) return;
    const res = await fetch(`/api/teachers/${id}`, {
        method: 'DELETE',
        headers: teacherAuthHeaders()
    });
    if (res.ok) loadTeachers();
}

document.getElementById('teacherForm')?.addEventListener('submit', async (e) => {
    e.preventDefault();
    const payload = {
        name: document.getElementById('tcName').value,
        email: document.getElementById('tcEmail').value,
        password: document.getElementById('tcPassword').value,
        phone: document.getElementById('tcPhone').value,
        qualification: document.getElementById('tcQualification').value
    };

    const res = await fetch('/api/teachers', {
        method: 'POST',
        headers: teacherAuthHeaders(),
        body: JSON.stringify(payload)
    });
    const data = await res.json();
    const msg = document.getElementById('teacherMsg');
    if (res.ok) {
        msg.textContent = 'Teacher added successfully!';
        e.target.reset();
        loadTeachers();
    } else {
        msg.textContent = data.error || 'Failed to add teacher';
    }
});

document.getElementById('teacherSearch')?.addEventListener('input', (e) => {
    loadTeachers(e.target.value);
});

loadTeachers();